package reader

import (
	"encoding/json"
	"net/http"
	"sync"
)

// Server holds the in-memory book catalog and serves grimoire's reader API.
// The catalog is rebuilt at construction time and again on demand via
// POST /api/rescan — see catalog.go's Scan for why there is no filesystem
// watcher keeping it live automatically.
type Server struct {
	libraryDir string

	mu      sync.RWMutex
	catalog []Book
}

// NewServer builds a Server for the given library directory, performing an
// initial catalog scan before returning.
func NewServer(libraryDir string) (*Server, error) {
	s := &Server{libraryDir: libraryDir}
	if err := s.rescan(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) rescan() error {
	books, err := Scan(s.libraryDir)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.catalog = books
	s.mu.Unlock()
	return nil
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
	mux.HandleFunc("GET /api/books/{id...}", s.handleGetBook)
	mux.HandleFunc("POST /api/rescan", s.handleRescan)
	return mux
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleListBooks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.booksSnapshot())
}

func (s *Server) handleGetBook(w http.ResponseWriter, r *http.Request) {
	book, ok := s.findBook(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, book)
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

func (s *Server) handleRescan(w http.ResponseWriter, r *http.Request) {
	if err := s.rescan(); err != nil {
		http.Error(w, "rescan failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"books": len(s.booksSnapshot())})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
