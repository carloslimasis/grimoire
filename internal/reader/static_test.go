package reader

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestNewSPAHandlerServesRealFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":     {Data: []byte("<html>shell</html>")},
		"assets/app.js":  {Data: []byte("console.log(1)")},
		"assets/app.css": {Data: []byte("body{}")},
	}
	ts := httptest.NewServer(newSPAHandler(fsys))
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/assets/app.js")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 for a real file", resp.StatusCode)
	}
}

func TestNewSPAHandlerFallsBackToIndexForClientRoutes(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html": {Data: []byte("<html>shell</html>")},
	}
	ts := httptest.NewServer(newSPAHandler(fsys))
	defer ts.Close()

	// A React Router client-side route with no matching file on disk.
	resp, err := http.Get(ts.URL + "/read/epub/manning/Some_Book.epub")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (served index.html for a client-side route)", resp.StatusCode)
	}
}

// TestAPICatchAllPreventsSPAFallback is a regression test for a real bug
// caught during development: mounting the SPA handler at "/" meant an
// unmatched /api/... request — including one net/http's own ServeMux
// redirected here after cleaning a ".." out of the path, e.g.
// /api/books/file/manning/../../../etc/passwd cleans to /api/etc/passwd,
// which matches none of the book routes — fell through to the SPA
// fallback and got served index.html with a 200 instead of a 404. The fix
// is the "/api/" catch-all registered in Handler() between the concrete
// API routes and the bare "/" SPA fallback; this test rebuilds that same
// three-tier precedence directly against a fake filesystem so it runs
// without needing the real embedded frontend (the "embedweb" build tag).
func TestAPICatchAllPreventsSPAFallback(t *testing.T) {
	fsys := fstest.MapFS{"index.html": {Data: []byte("<html>shell</html>")}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/books", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/", http.NotFound)
	mux.Handle("/", newSPAHandler(fsys))

	ts := httptest.NewServer(mux)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books/file/manning/../../../etc/passwd")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 — an unmatched /api/ path must never fall through to the SPA shell", resp.StatusCode)
	}

	// A real client-side route still works.
	resp2, err := http.Get(ts.URL + "/read/epub/manning/Some_Book.epub")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 for a legitimate client-side route", resp2.StatusCode)
	}
}
