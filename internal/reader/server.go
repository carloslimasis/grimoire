package reader

import (
	"encoding/json"
	"maps"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Server holds the in-memory book catalog and reading progress, and serves
// grimoire's reader API. The catalog is rebuilt at construction time and
// again on demand via POST /api/rescan — see catalog.go's Scan for why
// there is no filesystem watcher keeping it live automatically.
type Server struct {
	libraryDir string
	configDir  string

	mu      sync.RWMutex
	catalog []Book

	// metaMu guards metaCache: per-file metadata keyed by book ID, reused
	// across rescans while the file's size and mtime are unchanged, so a
	// rescan only opens new or re-downloaded books.
	metaMu    sync.Mutex
	metaCache map[string]cachedMetadata

	progressMu sync.Mutex
	progress   *Progress

	settingsMu sync.Mutex
	settings   Settings

	annotationsMu sync.Mutex
	annotations   *annotationStore
	// annotationsErr is set when reader-annotations.json exists but can't be
	// read: the Reader still opens, but annotations are unavailable (and,
	// above all, never saved over the file) until it's fixed or moved.
	annotationsErr error

	// vaultMu serializes every write to the Vault Folder (vault.go), and
	// guards notebooks, the outcome of the last write of each Book's
	// Notebook by BookKey.
	vaultMu   sync.Mutex
	notebooks map[string]notebookStatus
	// PickFolder shows the OS's folder chooser for the Vault Folder,
	// returning "" when cancelled. The desktop app sets it to its native
	// dialog before serving; without it (the dev server) the UI asks for the
	// path as text.
	PickFolder func() (string, error)
}

// NewServer builds a Server for the given library directory, performing an
// initial catalog scan and loading any existing reading progress from
// configDir before returning.
func NewServer(libraryDir, configDir string) (*Server, error) {
	s := &Server{libraryDir: libraryDir, configDir: configDir}
	if err := s.rescan(); err != nil {
		return nil, err
	}
	progress, err := loadProgress(configDir)
	if err != nil {
		return nil, err
	}
	s.progress = progress
	settings, err := loadSettings(configDir)
	if err != nil {
		return nil, err
	}
	s.settings = settings
	s.annotations, s.annotationsErr = loadAnnotations(configDir)
	return s, nil
}

type cachedMetadata struct {
	size    int64
	modTime time.Time
	meta    Metadata
}

func (s *Server) rescan() error {
	books, err := Scan(s.libraryDir)
	if err != nil {
		return err
	}
	s.applyMetadata(books)
	sort.SliceStable(books, func(i, j int) bool {
		return strings.ToLower(books[i].Title) < strings.ToLower(books[j].Title)
	})
	s.mu.Lock()
	s.catalog = books
	s.mu.Unlock()
	return nil
}

// applyMetadata fills in each book's declared title, authors and publisher
// (metadata.go). A book whose metadata can't be read keeps its
// filename-derived title — never an error for the scan as a whole.
func (s *Server) applyMetadata(books []Book) {
	s.metaMu.Lock()
	defer s.metaMu.Unlock()
	fresh := make(map[string]cachedMetadata, len(books))
	for i := range books {
		b := &books[i]
		c, ok := s.metaCache[b.ID]
		if !ok || c.size != b.SizeBytes || !c.modTime.Equal(b.ModTime) {
			c = cachedMetadata{size: b.SizeBytes, modTime: b.ModTime}
			if path, err := resolvePath(s.libraryDir, b.ID); err == nil {
				c.meta, _ = readMetadata(path, b.Format)
			}
		}
		fresh[b.ID] = c // dropping deleted books from the cache
		if c.meta.Title != "" {
			b.Title = c.meta.Title
		}
		b.Authors = c.meta.Authors
		b.Publisher = c.meta.Publisher
	}
	s.metaCache = fresh
}

func (s *Server) booksSnapshot() []Book {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Book, len(s.catalog))
	copy(out, s.catalog)
	return out
}

func (s *Server) findBook(id string) (Book, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, b := range s.catalog {
		if b.ID == id {
			return b, true
		}
	}
	return Book{}, false
}

// BookWithProgress is what the API actually returns for a book: the
// derived catalog entry merged with whatever reading progress has been
// recorded for it. Progress is nil when the book has never been opened —
// this lets the frontend build "continue reading" (Progress.Location set)
// and "recently opened" (Progress.OpenedAt set) from a single already-
// fetched list, no per-book follow-up request needed.
type BookWithProgress struct {
	Book
	Progress *BookProgress `json:"progress,omitempty"`
	// Finished is when the Book (every file of it, by BookKey) was marked
	// Finished, RFC 3339; empty while it isn't (ADR-0009).
	Finished string `json:"finished,omitempty"`
}

func (s *Server) withProgress(b Book) BookWithProgress {
	s.progressMu.Lock()
	bp, ok := s.progress.Books[b.ID]
	finished := s.progress.Finished[b.BookKey]
	s.progressMu.Unlock()
	out := BookWithProgress{Book: b, Finished: finished}
	if ok {
		out.Progress = &bp
	}
	return out
}

// finishedOn is the date a Book was marked Finished (YYYY-MM-DD), or "".
func (s *Server) finishedOn(key string) string {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	if t, err := time.Parse(time.RFC3339, s.progress.Finished[key]); err == nil {
		return t.Local().Format(time.DateOnly)
	}
	return ""
}

// setFinished marks or unmarks book's Book as Finished. Marking an already
// Finished Book keeps its original date.
func (s *Server) setFinished(book Book, finished bool) error {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	_, was := s.progress.Finished[book.BookKey]
	if finished == was {
		return nil
	}
	if finished {
		s.progress.Finished[book.BookKey] = time.Now().UTC().Format(time.RFC3339)
	} else {
		delete(s.progress.Finished, book.BookKey)
	}
	return saveProgress(s.configDir, s.progress)
}

func (s *Server) booksWithProgressSnapshot() []BookWithProgress {
	books := s.booksSnapshot()
	out := make([]BookWithProgress, len(books))
	for i, b := range books {
		out[i] = s.withProgress(b)
	}
	return out
}

// position is a reading position as a reader page reports it.
type position struct {
	Location           string   `json:"location"`
	Fraction           *float64 `json:"fraction"`
	Chapter            string   `json:"chapter"`
	ChapterMinutesLeft *int     `json:"chapter_minutes_left"`
}

// saveLocation records a reading-position update (debounced client-side, so
// called at most a few times a minute) for book. Format is stamped from the
// catalog, not trusted from the request, since the server already knows it.
func (s *Server) saveLocation(book Book, pos position) error {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	bp := s.progress.Books[book.ID]
	bp.Format = book.Format
	bp.Location = pos.Location
	if pos.Fraction != nil {
		bp.Fraction = pos.Fraction
	}
	bp.Chapter = pos.Chapter
	bp.ChapterMinutesLeft = pos.ChapterMinutesLeft
	bp.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.progress.Books[book.ID] = bp
	return saveProgress(s.configDir, s.progress)
}

// saveOpened records that book was opened just now, independent of whether
// any reading position has been reported yet.
func (s *Server) saveOpened(book Book) error {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	bp := s.progress.Books[book.ID]
	bp.Format = book.Format
	bp.OpenedAt = time.Now().UTC().Format(time.RFC3339)
	s.progress.Books[book.ID] = bp
	return saveProgress(s.configDir, s.progress)
}

// Handler builds the complete API mux. Routes that address a single book
// (file, cover, progress, opened) put their action keyword *before* the
// {id...} wildcard rather than after: a Go 1.22+ ServeMux wildcard must be
// the final segment of a pattern, and book IDs themselves contain "/"
// ("{platform-slug}/{filename}"), so "/api/books/{id...}/file" is not a
// legal pattern. "/api/books/file/{id...}" is legal and, because it has one
// more literal segment than the plain "/api/books/{id...}" pattern, Go's
// mux prefers it automatically for matching requests — no ambiguity.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /api/books", s.handleListBooks)
	mux.HandleFunc("GET /api/books/file/{id...}", s.handleGetFile)
	mux.HandleFunc("GET /api/books/cover/{id...}", s.handleGetCover)
	mux.HandleFunc("PUT /api/books/progress/{id...}", s.handlePutProgress)
	mux.HandleFunc("POST /api/books/opened/{id...}", s.handlePostOpened)
	mux.HandleFunc("PUT /api/books/finished/{id...}", s.handlePutFinished)
	mux.HandleFunc("GET /api/books/{id...}", s.handleGetBook)
	mux.HandleFunc("POST /api/rescan", s.handleRescan)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("PUT /api/settings/language", s.handlePutLanguage)
	mux.HandleFunc("PUT /api/settings/shelf", s.handlePutShelf)
	mux.HandleFunc("PUT /api/settings/pdf/{id...}", s.handlePutPDFView)
	mux.HandleFunc("GET /api/books/annotations/{id...}", s.handleGetAnnotations)
	mux.HandleFunc("PUT /api/books/annotations/{id...}", s.handlePutAnnotations)
	mux.HandleFunc("GET /api/books/notebook/{id...}", s.handleGetNotebook)
	mux.HandleFunc("PUT /api/settings/vault", s.handlePutVault)
	mux.HandleFunc("POST /api/settings/vault/pick", s.handlePickVault)
	// A catch-all specifically for the /api/ subtree, registered *before*
	// the bare "/" SPA fallback below. Without it, any /api/... request
	// that doesn't match one of the exact patterns above — including one
	// net/http's own mux redirected here after cleaning a ".." out of the
	// path (e.g. .../file/manning/../../../etc/passwd cleans to
	// /api/etc/passwd, which matches none of the book routes) — would fall
	// through to the SPA handler and get served index.html with a 200
	// instead of a 404. Go's mux picks the most specific matching pattern,
	// and "/api/" is more specific than "/" but less specific than any of
	// the concrete api routes above, so this only ever catches the
	// otherwise-unmatched case.
	mux.HandleFunc("/api/", http.NotFound)
	mux.Handle("/", staticHandler())
	return withSecurityHeaders(mux)
}

// contentSecurityPolicy blocks every script that isn't the Reader's own
// bundle. foliate-js (ADR-0005) renders each EPUB section from a same-origin
// blob: URL in an iframe that must carry `allow-scripts` (a WebKit bug makes
// its events depend on it), so the iframe sandbox can't stop JavaScript
// embedded in a book — this policy is what does. Documents loaded from blob:
// inherit it. foliate-js's own docs make CSP a hard requirement.
//
//   - script-src: our bundle only; 'wasm-unsafe-eval' lets pdf.js compile
//     its WebAssembly image decoders without allowing JS eval.
//   - style-src 'unsafe-inline': books ship <style> blocks and foliate-js
//     injects its own; styles can't execute code.
//   - blob:/data: for the book's own images, fonts and section documents.
//   - No frame-ancestors: the section documents inherit this policy, and
//     WebKit (Safari, and the desktop app's webview on macOS and Linux)
//     enforces an inherited frame-ancestors on them — 'none' made every
//     section refuse to load inside the reader's own iframe, so EPUBs never
//     opened there (Chromium doesn't apply it, which is why only WebKit broke).
//     Clickjacking protection for the Reader's own pages comes from
//     X-Frame-Options instead, a response header blob: documents don't
//     inherit.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' 'wasm-unsafe-eval'; " +
	"style-src 'self' 'unsafe-inline' blob:; " +
	"img-src 'self' blob: data:; " +
	"font-src 'self' blob: data:; " +
	"connect-src 'self' blob: data:; " +
	"media-src 'self' blob: data:; " +
	"worker-src 'self' blob:; " +
	"frame-src 'self' blob:; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'none'"

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleListBooks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.booksWithProgressSnapshot())
}

func (s *Server) handleGetBook(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, s.withProgress(book))
}

// handlePutProgress records a reading-position update. Body:
// {"location": "…", "fraction": 0.42, "chapter": "…",
// "chapter_minutes_left": 3} — location is an EPUB CFI string or a
// stringified PDF page number, opaque to the server. The rest is optional:
// fraction (0–1) is how far through the file that is; chapter and
// chapter_minutes_left are what the Shelf shows about it.
func (s *Server) handlePutProgress(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	var body position
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if body.Location == "" {
		http.Error(w, "location is required", http.StatusBadRequest)
		return
	}
	if f := body.Fraction; f != nil && (*f < 0 || *f > 1) {
		http.Error(w, "fraction must be between 0 and 1", http.StatusBadRequest)
		return
	}
	if m := body.ChapterMinutesLeft; m != nil && *m < 0 {
		http.Error(w, "chapter_minutes_left must not be negative", http.StatusBadRequest)
		return
	}
	if err := s.saveLocation(book, body); err != nil {
		http.Error(w, "saving progress failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePutFinished marks or unmarks the Book a file belongs to as Finished.
// Body: {"finished": true}. Any file of the Book addresses it, since the
// state belongs to the Book (ADR-0009); its Notebook follows (ADR-0008).
func (s *Server) handlePutFinished(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Finished *bool `json:"finished"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Finished == nil {
		http.Error(w, `body must be {"finished": true|false}`, http.StatusBadRequest)
		return
	}
	if err := s.setFinished(book, *body.Finished); err != nil {
		http.Error(w, "saving progress failed", http.StatusInternalServerError)
		return
	}
	s.syncNotebooks([]string{book.BookKey})
	w.WriteHeader(http.StatusNoContent)
}

// handlePostOpened marks a book as opened right now. Called once when a
// reader page mounts, independent of any progress update.
func (s *Server) handlePostOpened(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.saveOpened(book); err != nil {
		http.Error(w, "saving progress failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.findBook(id); !ok {
		http.NotFound(w, r)
		return
	}
	path, err := resolvePath(s.libraryDir, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path)
}

// handleGetCover serves a book's cover image. EPUB, MOBI and AZW3 covers
// are extracted (and cached) server-side; PDFs always 404 here — see cover.go's coverFor
// and docs/adr/0003 for why PDF thumbnails are generated client-side
// instead.
func (s *Server) handleGetCover(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, contentType, err := s.coverFor(book)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	// The cache key already encodes the book's mtime, so a re-download
	// naturally produces a new URL-equivalent lookup — safe to cache long.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(data)
}

func (s *Server) handleRescan(w http.ResponseWriter, r *http.Request) {
	if err := s.rescan(); err != nil {
		http.Error(w, "rescan failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]int{"books": len(s.booksSnapshot())})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	s.settingsMu.Lock()
	settings := s.settings
	s.settingsMu.Unlock()
	writeJSON(w, settings)
}

// handlePutSettings replaces the typography. Body: {"typography": {...}},
// complete; anything out of range is rejected rather than clamped, since the
// UI only ever sends values it offered. Per-book PDF views have their own
// route (handlePutPDFView), so a typography change can never clobber them.
func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Typography *Typography `json:"typography"`
	}
	if !decodeStrict(w, r, &body) || body.Typography == nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := body.Typography.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.updateSettings(w, func(settings *Settings) { settings.Typography = *body.Typography })
}

// handlePutLanguage records the Interface Language. Body: {"language":
// "auto" | "pt-BR" | "en"}. Its own route, like the PDF views, so neither it
// nor a typography change can clobber the other.
// handlePutShelf saves the Shelf's sort and grouping. Body:
// {"sort": "title", "group": "platform"}.
func (s *Server) handlePutShelf(w http.ResponseWriter, r *http.Request) {
	var view ShelfView
	if !decodeStrict(w, r, &view) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := view.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.updateSettings(w, func(settings *Settings) { settings.Shelf = view })
}

func (s *Server) handlePutLanguage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Language *string `json:"language"`
	}
	if !decodeStrict(w, r, &body) || body.Language == nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := validateLanguage(*body.Language); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.updateSettings(w, func(settings *Settings) { settings.Language = *body.Language })
}

// handlePutPDFView records how one PDF is shown (zoom, fit, layout).
func (s *Server) handlePutPDFView(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok || book.Format != "pdf" {
		http.NotFound(w, r)
		return
	}
	var view PDFView
	if !decodeStrict(w, r, &view) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := view.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.updateSettings(w, func(settings *Settings) {
		if settings.PDF == nil {
			settings.PDF = map[string]PDFView{}
		}
		settings.PDF[book.ID] = view
	})
}

// updateSettings applies change to a copy of the settings, saves it, and only
// then makes it current — a failed write leaves memory and disk agreeing.
func (s *Server) updateSettings(w http.ResponseWriter, change func(*Settings)) bool {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	next := s.settings
	next.PDF = maps.Clone(s.settings.PDF)
	change(&next)
	if err := saveSettings(s.configDir, next); err != nil {
		http.Error(w, "saving settings failed", http.StatusInternalServerError)
		return false
	}
	s.settings = next
	w.WriteHeader(http.StatusNoContent)
	return true
}

func (s *Server) handleGetAnnotations(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.annotationsMu.Lock()
	if s.annotationsErr != nil {
		s.annotationsMu.Unlock()
		annotationsUnavailable(w, s.annotationsErr)
		return
	}
	list := s.annotations.Books[book.ID]
	s.annotationsMu.Unlock()
	if list == nil {
		list = []Annotation{}
	}
	writeJSON(w, list)
}

// handlePutAnnotations replaces one file's annotations wholesale (the UI
// sends its whole list after each change, debounced). An empty list removes
// the file's entry.
func (s *Server) handlePutAnnotations(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	var list []Annotation
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAnnotationsBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&list); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := validateAnnotations(list); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if !s.replaceAnnotations(w, book.ID, list) {
		return
	}
	// The annotations are saved whatever happens next: the Notebook is a
	// copy, and a failure to write it is reported on its own (GET
	// /api/books/notebook), never as a failed save (ADR-0008).
	s.syncNotebooks([]string{book.BookKey})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) replaceAnnotations(w http.ResponseWriter, id string, list []Annotation) bool {
	s.annotationsMu.Lock()
	defer s.annotationsMu.Unlock()
	if s.annotationsErr != nil {
		annotationsUnavailable(w, s.annotationsErr)
		return false
	}
	next := &annotationStore{Books: maps.Clone(s.annotations.Books)}
	if len(list) == 0 {
		delete(next.Books, id)
	} else {
		next.Books[id] = list
	}
	if err := saveAnnotations(s.configDir, next); err != nil {
		http.Error(w, "saving annotations failed", http.StatusInternalServerError)
		return false
	}
	s.annotations = next
	return true
}

func annotationsUnavailable(w http.ResponseWriter, err error) {
	http.Error(w, err.Error()+" — fix or move the file to use annotations again", http.StatusServiceUnavailable)
}

// decodeStrict decodes a small JSON body into v, rejecting unknown fields.
func decodeStrict(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	return dec.Decode(v) == nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
