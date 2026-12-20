package reader

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Notebooks in the Vault Folder (ADR-0008). The Reader writes a Book's
// Notebook every time its annotations are saved, and every Notebook that is
// missing or stale when the app starts or the Vault Folder is chosen. Writes
// are best-effort by design: whatever goes wrong here is kept as the
// Notebook's status for the UI to show, never turned into a failed save.

// notebookStatus is the outcome of the last attempt to write one Notebook.
type notebookStatus struct {
	// Path is where the Notebook is, relative to the Vault Folder.
	Path  string `json:"path,omitempty"`
	Error string `json:"error,omitempty"`
}

func (s *Server) vaultDir() string {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	return s.settings.VaultDir
}

// SyncNotebooks writes every Notebook that is missing or out of date: one
// for each Book with highlights, plus every Notebook already in the Vault
// Folder (a Book whose highlights were all deleted gets an empty region). A
// no-op while no Vault Folder is set. The desktop app calls it at start-up.
func (s *Server) SyncNotebooks() {
	dir := s.vaultDir()
	if dir == "" {
		return
	}
	keys := map[string]bool{}
	byID := map[string]string{}
	for _, b := range s.booksSnapshot() {
		byID[b.ID] = b.BookKey
	}
	s.annotationsMu.Lock()
	if s.annotationsErr == nil {
		for id, list := range s.annotations.Books {
			if key, ok := byID[id]; ok && len(notebookHighlights(list)) > 0 {
				keys[key] = true
			}
		}
	}
	s.annotationsMu.Unlock()
	if index, err := indexNotebooks(dir); err == nil {
		for key := range index {
			keys[key] = true
		}
	}
	s.syncNotebooks(slices.Sorted(maps.Keys(keys)))
}

// syncNotebooks writes the Notebooks of the given Books (by BookKey).
func (s *Server) syncNotebooks(keys []string) {
	dir := s.vaultDir()
	if dir == "" || len(keys) == 0 {
		return
	}
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	if s.notebooks == nil {
		s.notebooks = map[string]notebookStatus{}
	}
	index, err := indexNotebooks(dir)
	for _, key := range keys {
		if err != nil {
			s.notebooks[key] = notebookStatus{Error: err.Error()}
			continue
		}
		path, err := s.writeNotebook(dir, index, key)
		status := notebookStatus{}
		if path != "" {
			status.Path, _ = filepath.Rel(dir, path)
		}
		if err != nil {
			status.Error = err.Error()
		}
		s.notebooks[key] = status
	}
}

// notebookContent gathers what a Book's Notebook says: the Book itself and
// the highlights of each of its files. ok is false when the Book is no
// longer in the Local Library (its Notebook, if any, is then left as is).
func (s *Server) notebookContent(key string) (notebookBook, []notebookFile, bool, error) {
	var files []Book
	for _, b := range s.booksSnapshot() {
		if b.BookKey == key {
			files = append(files, b)
		}
	}
	if len(files) == 0 {
		return notebookBook{}, nil, false, nil
	}
	// The metadata of a reflowable format is the book's own; a PDF's title
	// often comes from its file name. Prefer the first file that has authors.
	slices.SortFunc(files, func(a, b Book) int { return strings.Compare(a.ID, b.ID) })
	meta := files[0]
	for _, f := range files {
		if len(f.Authors) > 0 {
			meta = f
			break
		}
	}
	book := notebookBook{
		Key: key, Title: meta.Title, Authors: meta.Authors,
		Publisher: meta.Publisher, Platform: meta.Platform,
		Finished: s.finishedOn(key),
	}

	s.annotationsMu.Lock()
	defer s.annotationsMu.Unlock()
	if s.annotationsErr != nil {
		return book, nil, false, errors.New("annotations are unavailable: " + s.annotationsErr.Error())
	}
	out := make([]notebookFile, 0, len(files))
	for _, f := range files {
		out = append(out, notebookFile{Format: f.Format, Highlights: notebookHighlights(s.annotations.Books[f.ID])})
	}
	return book, out, true, nil
}

func hasHighlights(files []notebookFile) bool {
	for _, f := range files {
		if len(f.Highlights) > 0 {
			return true
		}
	}
	return false
}

// writeNotebook creates or updates one Book's Notebook and returns its path.
// index (BookKey → path) is updated when a Notebook is created.
func (s *Server) writeNotebook(dir string, index map[string]string, key string) (string, error) {
	book, files, ok, err := s.notebookContent(key)
	path := index[key]
	if err != nil || !ok {
		return path, err
	}
	now := time.Now().UTC().Format(time.RFC3339)

	if path == "" {
		if !hasHighlights(files) {
			return "", nil // nothing to say yet: no file
		}
		name, err := notebookName(book.Title, book.Platform, func(name string) bool {
			return exists(filepath.Join(dir, name)) ||
				// An older macOS keeps a file that is only in iCloud as a
				// hidden ".Name.icloud" placeholder: the name is taken.
				exists(filepath.Join(dir, "."+name+".icloud"))
		})
		if err != nil {
			return "", err
		}
		if err := writeFileAtomic(dir, name, []byte(newNotebook(book, files, now))); err != nil {
			return "", fmt.Errorf("writing the Notebook: %w", err)
		}
		path = filepath.Join(dir, name)
		index[key] = path
		return path, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return path, fmt.Errorf("reading the Notebook: %w", err)
	}
	updated, changed, err := updateNotebook(string(data), book, renderNotebookRegion(book, files), now)
	if err != nil {
		return path, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if !changed {
		return path, nil
	}
	if err := writeFileAtomic(filepath.Dir(path), filepath.Base(path), []byte(updated)); err != nil {
		return path, fmt.Errorf("writing the Notebook: %w", err)
	}
	return path, nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// indexNotebooks finds every Notebook under the Vault Folder, subfolders
// included, by its grimoire_book property — so the user may rename a
// Notebook or move it within the Vault Folder. Hidden folders (.obsidian,
// .trash) are skipped. If two files claim one Book, the first in path order
// wins.
func indexNotebooks(dir string) (map[string]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("the Vault Folder is unavailable: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("the Vault Folder %s is not a folder", dir)
	}
	index := map[string]string{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable entry is just not a Notebook
		}
		hidden := strings.HasPrefix(d.Name(), ".")
		if d.IsDir() {
			if hidden && path != dir {
				return filepath.SkipDir
			}
			return nil
		}
		if hidden || !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(path), ".md") {
			return nil
		}
		if key := readNotebookKey(path); key != "" {
			if _, taken := index[key]; !taken {
				index[key] = path
			}
		}
		return nil
	})
	return index, err
}

// maxFrontmatterLines bounds how much of a Markdown file is read to find its
// grimoire_book property.
const maxFrontmatterLines = 200

// readNotebookKey reads only a file's frontmatter, not the whole note.
func readNotebookKey(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	var lines []string
	for sc.Scan() && len(lines) < maxFrontmatterLines {
		lines = append(lines, sc.Text())
		if len(lines) == 1 && strings.TrimRight(lines[0], "\r") != "---" {
			return ""
		}
		if len(lines) > 1 && strings.TrimRight(sc.Text(), "\r") == "---" {
			return notebookKeyOf(strings.Join(lines, "\n"))
		}
	}
	return ""
}

// notebookView is GET /api/books/notebook's answer: the Book's Notebook as
// Markdown (what "Copy Markdown" and "Download .md" give), and how the Vault
// Folder copy stands.
type notebookView struct {
	Markdown string `json:"markdown"`
	// Filename is the name to download the Markdown as.
	Filename string `json:"filename"`
	// Highlights counts the highlights in it, across the Book's files.
	Highlights int       `json:"highlights"`
	Vault      vaultView `json:"vault"`
}

type vaultView struct {
	// Dir is the Vault Folder, "" when Notebooks are off.
	Dir string `json:"dir"`
	// CanPick says the app can show a native folder chooser.
	CanPick bool `json:"can_pick"`
	notebookStatus
}

func (s *Server) handleGetNotebook(w http.ResponseWriter, r *http.Request) {
	file, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	book, files, ok, err := s.notebookContent(file.BookKey)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	if !ok { // removed by a rescan since the lookup above
		http.NotFound(w, r)
		return
	}
	view := notebookView{
		Markdown: newNotebook(book, files, time.Now().UTC().Format(time.RFC3339)),
		Vault:    vaultView{Dir: s.vaultDir(), CanPick: s.PickFolder != nil},
	}
	for _, f := range files {
		view.Highlights += len(f.Highlights)
	}
	view.Filename, _ = notebookName(book.Title, book.Platform, func(string) bool { return false })
	if view.Vault.Dir != "" {
		s.vaultMu.Lock()
		view.Vault.notebookStatus = s.notebooks[file.BookKey]
		s.vaultMu.Unlock()
	}
	writeJSON(w, view)
}

// handlePutVault sets the Vault Folder. Body: {"vault_dir": "…"}, an
// absolute path to an existing folder ("~/" is expanded), or "" to turn
// Notebooks off. Every Notebook is brought up to date right away.
func (s *Server) handlePutVault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VaultDir *string `json:"vault_dir"`
	}
	if !decodeStrict(w, r, &body) || body.VaultDir == nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	dir, err := cleanVaultDir(*body.VaultDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !s.updateSettings(w, func(settings *Settings) { settings.VaultDir = dir }) {
		return
	}
	s.vaultMu.Lock()
	s.notebooks = nil // statuses were about the previous folder
	s.vaultMu.Unlock()
	s.SyncNotebooks()
}

func cleanVaultDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", nil
	}
	if rest, ok := strings.CutPrefix(dir, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("finding the home folder: %w", err)
		}
		dir = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("the Vault Folder must be an absolute path")
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not an existing folder", dir)
	}
	return dir, nil
}

// handlePickVault shows the native folder chooser and answers the chosen
// path ({"path": "…"}, "" if cancelled) without saving it — the UI saves it
// through PUT /api/settings/vault. 501 when there is no chooser (the dev
// server), where the UI asks for the path as text instead.
func (s *Server) handlePickVault(w http.ResponseWriter, _ *http.Request) {
	if s.PickFolder == nil {
		http.Error(w, "no folder chooser", http.StatusNotImplemented)
		return
	}
	path, err := s.PickFolder()
	if err != nil {
		http.Error(w, "the folder chooser failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"path": path})
}
