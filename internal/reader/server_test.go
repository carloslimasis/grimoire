package reader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T) (srv *Server, libraryDir, configDir string) {
	t.Helper()
	libraryDir = t.TempDir()
	configDir = t.TempDir()
	mustWriteFile(t, filepath.Join(libraryDir, "manning", "Real_Book.epub"), "epub-bytes")
	srv, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv, libraryDir, configDir
}

func TestHandleListBooks(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books")
	if err != nil {
		t.Fatalf("GET /api/books: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var books []Book
	if err := json.NewDecoder(resp.Body).Decode(&books); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(books) != 1 || books[0].ID != "manning/Real_Book.epub" {
		t.Fatalf("got %+v, want exactly the one seeded book", books)
	}
}

func TestHandleGetBook(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books/manning/Real_Book.epub")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	resp2, err := http.Get(ts.URL + "/api/books/manning/Nonexistent.epub")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for a nonexistent book", resp2.StatusCode)
	}
}

func TestHandleGetFile(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books/file/manning/Real_Book.epub")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

// TestHandleGetFileRejectsTraversal is the end-to-end version of id_test.go's
// adversarial table: a crafted ID must come back as a plain 404 over HTTP,
// never the contents of a file outside the library directory.
func TestHandleGetFileRejectsTraversal(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	for _, path := range []string{
		"/api/books/file/manning/../../../etc/passwd",
		"/api/books/file/not-a-real-platform/Real_Book.epub",
		"/api/books/file/manning/Real_Book.txt",
	} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", path, resp.StatusCode)
		}
	}
}

func TestHandleRescan(t *testing.T) {
	srv, dir, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	mustWriteFile(t, filepath.Join(dir, "leanpub", "New_Book.pdf"), "pdf-bytes")

	resp, err := http.Post(ts.URL+"/api/rescan", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/rescan: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	books := srv.booksSnapshot()
	if len(books) != 2 {
		t.Fatalf("after rescan, got %d books, want 2 (the newly added one should be picked up)", len(books))
	}
}

func TestHandlePutProgress(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, err := http.NewRequest(http.MethodPut, ts.URL+"/api/books/progress/manning/Real_Book.epub",
		strings.NewReader(`{"location":"epubcfi(/6/4!/4/2/1:0)"}`))
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT progress: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}

	getResp, err := http.Get(ts.URL + "/api/books/manning/Real_Book.epub")
	if err != nil {
		t.Fatalf("GET book: %v", err)
	}
	defer getResp.Body.Close()
	var book BookWithProgress
	if err := json.NewDecoder(getResp.Body).Decode(&book); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if book.Progress == nil || book.Progress.Location != "epubcfi(/6/4!/4/2/1:0)" {
		t.Fatalf("got progress %+v, want the CFI just saved", book.Progress)
	}
	if book.Progress.UpdatedAt == "" {
		t.Errorf("UpdatedAt was not stamped")
	}
}

func TestHandlePutProgressRejectsMissingLocation(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/books/progress/manning/Real_Book.epub",
		strings.NewReader(`{}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT progress: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an empty location", resp.StatusCode)
	}
}

func TestHandlePutProgressUnknownBook404s(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/books/progress/manning/Nonexistent.epub",
		strings.NewReader(`{"location":"1"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT progress: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for an unknown book", resp.StatusCode)
	}
}

func TestHandlePutProgressChapter(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	if code := putProgress(t, ts.URL, `{"location":"cfi-a","chapter":"Queues","chapter_minutes_left":0}`); code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", code)
	}
	p := srv.progress.Books["manning/Real_Book.epub"]
	if p.Chapter != "Queues" || p.ChapterMinutesLeft == nil || *p.ChapterMinutesLeft != 0 {
		t.Fatalf("progress = %+v, want chapter Queues with 0 minutes left", p)
	}

	// They describe the position, so a new one without them clears them.
	if code := putProgress(t, ts.URL, `{"location":"cfi-b"}`); code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", code)
	}
	p = srv.progress.Books["manning/Real_Book.epub"]
	if p.Chapter != "" || p.ChapterMinutesLeft != nil {
		t.Fatalf("progress = %+v, want no chapter", p)
	}

	if code := putProgress(t, ts.URL, `{"location":"cfi-c","chapter_minutes_left":-1}`); code != http.StatusBadRequest {
		t.Errorf("negative minutes: status = %d, want 400", code)
	}
}

func TestHandlePostOpened(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/books/opened/manning/Real_Book.epub", "application/json", nil)
	if err != nil {
		t.Fatalf("POST opened: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}

	listResp, err := http.Get(ts.URL + "/api/books")
	if err != nil {
		t.Fatalf("GET /api/books: %v", err)
	}
	defer listResp.Body.Close()
	var books []BookWithProgress
	if err := json.NewDecoder(listResp.Body).Decode(&books); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if len(books) != 1 || books[0].Progress == nil || books[0].Progress.OpenedAt == "" {
		t.Fatalf("got %+v, want OpenedAt stamped and Location still empty", books)
	}
	if books[0].Progress.Location != "" {
		t.Errorf("opening a book must not set Location — got %q", books[0].Progress.Location)
	}
}

// TestProgressSurvivesRestart confirms progress is actually persisted to
// disk, not just held in memory: a second Server pointed at the same
// configDir must see what the first one saved.
func TestProgressSurvivesRestart(t *testing.T) {
	srv, libraryDir, configDir := newTestServer(t)
	if err := srv.saveLocation(Book{ID: "manning/Real_Book.epub", Format: "epub"}, position{Location: "epubcfi(/6/4)"}); err != nil {
		t.Fatalf("saveLocation: %v", err)
	}

	restarted, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer (restart): %v", err)
	}
	book := restarted.withProgress(Book{ID: "manning/Real_Book.epub"})
	if book.Progress == nil || book.Progress.Location != "epubcfi(/6/4)" {
		t.Fatalf("progress did not survive restart: %+v", book.Progress)
	}
}

func TestHandleHealthz(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestHandlerSetsContentSecurityPolicy(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	for _, path := range []string{"/", "/healthz", "/api/books"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_ = resp.Body.Close()
		csp := resp.Header.Get("Content-Security-Policy")
		// Books can embed JavaScript; only the Reader's own bundle may run.
		if !strings.Contains(csp, "script-src 'self' 'wasm-unsafe-eval';") {
			t.Errorf("GET %s: CSP script-src = %q, want only 'self' (+ wasm)", path, csp)
		}
		if strings.Contains(csp, "'unsafe-eval'") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
			t.Errorf("GET %s: CSP must not allow eval or inline scripts: %q", path, csp)
		}
		// Inherited by the blob: section documents, where WebKit enforces it
		// and the reader's own iframe would refuse every section.
		if strings.Contains(csp, "frame-ancestors") {
			t.Errorf("GET %s: CSP must not set frame-ancestors (breaks EPUBs in WebKit): %q", path, csp)
		}
		if got := resp.Header.Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("GET %s: X-Frame-Options = %q, want DENY", path, got)
		}
		if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("GET %s: X-Content-Type-Options = %q, want nosniff", path, got)
		}
	}
}

func getBooks(t *testing.T, url string) []BookWithProgress {
	t.Helper()
	resp, err := http.Get(url + "/api/books")
	if err != nil {
		t.Fatalf("GET /api/books: %v", err)
	}
	defer resp.Body.Close()
	var books []BookWithProgress
	if err := json.NewDecoder(resp.Body).Decode(&books); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	return books
}

// The Shelf shows what a book declares about itself, groups its formats by
// book_key, and falls back to the filename when there's nothing declared.
func TestHandleListBooksCarriesMetadataAndBookKey(t *testing.T) {
	libraryDir, configDir := t.TempDir(), t.TempDir()
	writeEPUBWithOPF(t, filepath.Join(libraryDir, "manning", "Go_in_Action.epub"), `
    <dc:title>Go in Action, Second Edition</dc:title>
    <dc:creator>Ana Souza</dc:creator>
    <dc:publisher>Manning</dc:publisher>`)
	mustWriteFile(t, filepath.Join(libraryDir, "manning", "Go_in_Action.pdf"), "pdf-bytes")
	srv, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	byID := map[string]BookWithProgress{}
	for _, b := range getBooks(t, ts.URL) {
		byID[b.ID] = b
	}
	epub, pdf := byID["manning/Go_in_Action.epub"], byID["manning/Go_in_Action.pdf"]
	if epub.Title != "Go in Action, Second Edition" || len(epub.Authors) != 1 || epub.Publisher != "Manning" {
		t.Errorf("epub = %+v, want its declared metadata", epub.Book)
	}
	if pdf.Title != "Go in Action" || pdf.Authors != nil {
		t.Errorf("pdf = %+v, want the filename title and no authors", pdf.Book)
	}
	if epub.BookKey != "manning/Go_in_Action" || pdf.BookKey != epub.BookKey {
		t.Errorf("book keys = %q, %q; want both manning/Go_in_Action", epub.BookKey, pdf.BookKey)
	}
}

func TestRescanRereadsChangedMetadata(t *testing.T) {
	libraryDir, configDir := t.TempDir(), t.TempDir()
	path := filepath.Join(libraryDir, "pragprog", "Book.epub")
	writeEPUBWithOPF(t, path, `<dc:title>First Title</dc:title>`)
	srv, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	writeEPUBWithOPF(t, path, `<dc:title>Re-downloaded, Longer Title</dc:title>`)
	if err := os.Chtimes(path, time.Now().Add(time.Hour), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := srv.rescan(); err != nil {
		t.Fatalf("rescan: %v", err)
	}
	if got := srv.booksSnapshot()[0].Title; got != "Re-downloaded, Longer Title" {
		t.Errorf("Title after rescan = %q, want the re-downloaded file's", got)
	}
}

func putProgress(t *testing.T, url, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+"/api/books/progress/manning/Real_Book.epub", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT progress: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestHandlePutProgressStoresFraction(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	if code := putProgress(t, ts.URL, `{"location":"cfi-a","fraction":0.25}`); code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", code)
	}
	// A later update without a fraction keeps the last known one.
	if code := putProgress(t, ts.URL, `{"location":"cfi-b"}`); code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", code)
	}
	p := getBooks(t, ts.URL)[0].Progress
	if p == nil || p.Location != "cfi-b" || p.Fraction == nil || *p.Fraction != 0.25 {
		t.Fatalf("progress = %+v, want location cfi-b with fraction 0.25", p)
	}
}

func TestHandlePutProgressRejectsOutOfRangeFraction(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	for _, f := range []string{"-0.1", "1.5"} {
		if code := putProgress(t, ts.URL, `{"location":"x","fraction":`+f+`}`); code != http.StatusBadRequest {
			t.Errorf("fraction %s: status = %d, want 400", f, code)
		}
	}
}

func TestHandleGetCoverServesMOBICover(t *testing.T) {
	libraryDir, configDir := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(libraryDir, "humble-bundle", "Kindle_Book.azw3"), string(testMOBI{
		fullName: "Kindle Book",
		encoding: 65001,
		exth:     []exthRecord{{exthCoverOffset, u32(0)}},
		images:   [][]byte{testPNG},
	}.build()))
	srv, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books/cover/humble-bundle/Kindle_Book.azw3")
	if err != nil {
		t.Fatalf("GET cover: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("status %d, type %q; want 200 image/png", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}
