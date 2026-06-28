package leanpub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/carloslimasis/grimoire/internal/platform"
)

func TestParseCookieHeader(t *testing.T) {
	tests := []struct {
		name       string
		in         string
		wantPairs  int
		wantFirstK string
		wantFirstV string
	}{
		{"single pair", "_session=abc", 1, "_session", "abc"},
		{"two pairs", "_session=abc; csrf=xyz", 2, "_session", "abc"},
		{"trailing semicolon tolerated", "_session=abc;", 1, "_session", "abc"},
		{"whitespace trimmed", "  _session = abc  ;  csrf = xyz  ", 2, "_session", "abc"},
		{"missing equals skipped", "_session=abc; garbage; csrf=xyz", 2, "_session", "abc"},
		{"empty name skipped", "=valueOnly; _session=abc", 1, "_session", "abc"},
		{"value with equals signs in it", "token=a=b=c", 1, "token", "a=b=c"},
		{"empty input", "", 0, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseCookieHeader(tt.in)
			if len(got) != tt.wantPairs {
				t.Fatalf("got %d cookies, want %d: %+v", len(got), tt.wantPairs, got)
			}
			if tt.wantPairs > 0 {
				if got[0].Name != tt.wantFirstK || got[0].Value != tt.wantFirstV {
					t.Errorf("first cookie = %s=%s, want %s=%s",
						got[0].Name, got[0].Value, tt.wantFirstK, tt.wantFirstV)
				}
			}
		})
	}
}

func TestNew_rejectsEmptyCookie(t *testing.T) {
	_, err := New("")
	if err == nil {
		t.Fatal("expected error for empty cookie")
	}
	if !strings.Contains(err.Error(), "cookie is empty") {
		t.Errorf("error should mention empty cookie: %v", err)
	}
}

func TestNew_rejectsMalformedCookie(t *testing.T) {
	_, err := New("just a value with no equals sign")
	if err == nil {
		t.Fatal("expected error for malformed cookie")
	}
	if !strings.Contains(err.Error(), "no name=value pairs") {
		t.Errorf("error should mention name=value pairs: %v", err)
	}
}

func TestNew_accepts(t *testing.T) {
	lp, err := New("_session=abc; csrf=xyz")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lp == nil {
		t.Fatal("expected non-nil Leanpub")
	}
	if lp.Name() != "leanpub" {
		t.Errorf("Name = %q, want leanpub", lp.Name())
	}
}

func TestBooks_redirectToSignInSurfacesExpiry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Mimic Leanpub's behaviour for an unauthenticated /library request.
		http.Redirect(w, r, "/sign_in?redirectTo=%2Flibrary", http.StatusFound)
	}))
	t.Cleanup(srv.Close)

	originalURL, originalHost := libraryURL, host
	libraryURL = srv.URL + "/library"
	host = srv.URL
	t.Cleanup(func() { libraryURL, host = originalURL, originalHost })

	lp, err := New("_session=stale")
	if err != nil {
		t.Fatal(err)
	}
	_, err = lp.Books(context.Background())
	if err == nil {
		t.Fatal("expected error when redirected to /sign_in")
	}
	if !strings.Contains(err.Error(), "/sign_in") || !strings.Contains(err.Error(), "expired") {
		t.Errorf("error %q should surface cookie expiry actionably", err)
	}
}

func TestBooks_non200SurfacesStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	originalURL, originalHost := libraryURL, host
	libraryURL = srv.URL + "/library"
	host = srv.URL
	t.Cleanup(func() { libraryURL, host = originalURL, originalHost })

	lp, _ := New("_session=abc")
	_, err := lp.Books(context.Background())
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("got err %v, want 503 mention", err)
	}
}

func TestBooks_sendsCookies(t *testing.T) {
	var seenSession, seenCSRF string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("_session"); err == nil {
			seenSession = c.Value
		}
		if c, err := r.Cookie("csrf"); err == nil {
			seenCSRF = c.Value
		}
		_, _ = w.Write([]byte("<html><body>library</body></html>"))
	}))
	t.Cleanup(srv.Close)
	originalURL, originalHost := libraryURL, host
	libraryURL = srv.URL + "/library"
	host = srv.URL
	t.Cleanup(func() { libraryURL, host = originalURL, originalHost })

	lp, _ := New("_session=session-val; csrf=csrf-val")
	// We expect parseLibrary's placeholder error here, but the cookies must
	// have already reached the server by then.
	_, _ = lp.Books(context.Background())
	if seenSession != "session-val" {
		t.Errorf("server saw session cookie %q, want session-val", seenSession)
	}
	if seenCSRF != "csrf-val" {
		t.Errorf("server saw csrf cookie %q, want csrf-val", seenCSRF)
	}
}

func TestParseLibrary_emptyBody(t *testing.T) {
	_, err := parseLibrary(nil)
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("got err %v, want empty mention", err)
	}
}

func TestParseLibrary_missingStreamPayloadIsActionable(t *testing.T) {
	_, err := parseLibrary([]byte("<html><body>no react router here</body></html>"))
	if err == nil {
		t.Fatal("expected error when streamController.enqueue is absent")
	}
	if !strings.Contains(err.Error(), "streamController.enqueue") {
		t.Errorf("error %q should mention the missing payload", err)
	}
}

func TestParseLibrary_extractsBooksFromTurboStream(t *testing.T) {
	// Minimal hand-crafted React-Router stream: one book with both formats,
	// one book PDF-only, and one with no formats (must be skipped).
	nodes := []any{
		map[string]any{"_1": 2},       // 0: root
		"loaderData",                  // 1
		map[string]any{"_3": 4},       // 2: loaderData
		"routes/library+/books/route", // 3
		map[string]any{"_5": 6},       // 4: route data
		"libraryBooks",                // 5
		[]any{7.0, 19.0, 20.0},        // 6: book refs
		map[string]any{ // 7: book #1 — both formats
			"_8": 9, "_10": 11, "_12": 13, "_14": 15, "_16": 17, "_16b": 17,
			"_18": 17,
		},
		"id",            // 8
		"gid-book-1",    // 9
		"title",         // 10
		"My Book",       // 11
		"authorString",  // 12
		"Some Author",   // 13
		"pdfAvailable",  // 14
		true,            // 15
		"epubAvailable", // 16
		nil,             // 17 (unused gap before reusing index 17)
		nil,             // 18 (unused)
		map[string]any{ // 19: book #2 — PDF only (epubAvailable=false)
			"_8": 21, "_10": 22, "_12": 23, "_14": 15, "_16": 24,
		},
		map[string]any{ // 20: book #3 — no formats available, must be skipped
			"_8": 25, "_10": 26, "_12": 13, "_14": 24, "_16": 24,
		},
		"gid-book-2", // 21
		"PDF Only",   // 22
		"Author Two", // 23
		false,        // 24
		"gid-book-3", // 25
		"No Formats", // 26
	}
	// Patch book #1 to use the correct keys (_14 → pdfAvailable=true,
	// _16 → epubAvailable=true). The _16b/_18 placeholders above are noise
	// the decoder should silently drop.
	nodes[7] = map[string]any{
		"_8": 9, "_10": 11, "_12": 13, "_14": 15, "_16": 15,
	}
	jsonBytes, err := json.Marshal(nodes)
	if err != nil {
		t.Fatal(err)
	}
	jsEscaped := strings.ReplaceAll(string(jsonBytes), `\`, `\\`)
	jsEscaped = strings.ReplaceAll(jsEscaped, `"`, `\"`)
	html := []byte(`<html><body><script>window.__reactRouterContext.streamController.enqueue("` + jsEscaped + `")</script></body></html>`)

	books, err := parseLibrary(html)
	if err != nil {
		t.Fatalf("parseLibrary: %v", err)
	}
	if len(books) != 2 {
		t.Fatalf("got %d books, want 2 (book #3 had no formats and must be skipped): %+v", len(books), books)
	}

	if books[0].Title != "My Book" || books[0].ID != "gid-book-1" || books[0].Platform != "leanpub" {
		t.Errorf("book[0] = %+v, want title=My Book id=gid-book-1 platform=leanpub", books[0])
	}
	if len(books[0].Authors) != 1 || books[0].Authors[0] != "Some Author" {
		t.Errorf("book[0] authors = %+v, want [Some Author]", books[0].Authors)
	}
	if len(books[0].Formats) != 2 || books[0].Formats[0] != "pdf" || books[0].Formats[1] != "epub" {
		t.Errorf("book[0] formats = %+v, want [pdf epub]", books[0].Formats)
	}
	if books[0].URLs != nil {
		t.Errorf("book[0] URLs should be nil — Leanpub resolves URLs lazily in Download; got %+v", books[0].URLs)
	}

	if books[1].ID != "gid-book-2" || len(books[1].Formats) != 1 || books[1].Formats[0] != "pdf" {
		t.Errorf("book[1] = %+v, want gid-book-2 with only pdf format", books[1])
	}
}

func TestFindDownloadPath(t *testing.T) {
	page := []byte(`
		<a href="/library/books/Z2lkOi8v">Back</a>
		<a class="download-button" href="/s/FC7DEADAFB434B949D9F556BF21E1669.pdf">Download PDF</a>
		<a class="download-button" href="/s/AABBCCDDEEFF11223344556677889900.epub">Download EPUB</a>
		<a href="https://leanpub.com/foo.pdf">unrelated public download</a>`)

	if got, ok := findDownloadPath(page, "pdf"); !ok || got != "/s/FC7DEADAFB434B949D9F556BF21E1669.pdf" {
		t.Errorf("pdf: got (%q, %v), want (/s/FC7DEAD….pdf, true)", got, ok)
	}
	if got, ok := findDownloadPath(page, "EPUB"); !ok || got != "/s/AABBCCDDEEFF11223344556677889900.epub" {
		t.Errorf("epub (case-insensitive): got (%q, %v)", got, ok)
	}
	if _, ok := findDownloadPath(page, "mobi"); ok {
		t.Errorf("mobi: want not-found")
	}
}

func TestDownload_fetchesDetailPageThenSignedURL(t *testing.T) {
	var detailHits, downloadHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/library/books/"):
			detailHits++
			_, _ = w.Write([]byte(`<html><body>
				<a href="/s/DEADBEEF00FF.pdf">Download PDF</a>
				<a href="/s/DEADBEEF00FF.epub">Download EPUB</a>
			</body></html>`))
		case strings.HasPrefix(r.URL.Path, "/s/"):
			downloadHits++
			_, _ = w.Write([]byte("PDF DATA"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	originalHost, originalTmpl := host, bookURLTmpl
	host = srv.URL
	bookURLTmpl = srv.URL + "/library/books/%s"
	t.Cleanup(func() { host, bookURLTmpl = originalHost, originalTmpl })

	lp, _ := New("_session=abc")
	tmp := t.TempDir() + "/book.pdf"
	book := platform.Book{ID: "GID123", Title: "Test", Formats: []string{"pdf"}}
	if err := lp.Download(context.Background(), book, "pdf", tmp); err != nil {
		t.Fatalf("download: %v", err)
	}
	if detailHits != 1 || downloadHits != 1 {
		t.Errorf("hits: detail=%d download=%d, want 1/1", detailHits, downloadHits)
	}
}

func TestDownload_missingDownloadLinkIsActionable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body>no download links here</body></html>`))
	}))
	t.Cleanup(srv.Close)

	originalHost, originalTmpl := host, bookURLTmpl
	host = srv.URL
	bookURLTmpl = srv.URL + "/library/books/%s"
	t.Cleanup(func() { host, bookURLTmpl = originalHost, originalTmpl })

	lp, _ := New("_session=abc")
	book := platform.Book{ID: "GID123", Title: "Test", Formats: []string{"pdf"}}
	err := lp.Download(context.Background(), book, "pdf", t.TempDir()+"/book.pdf")
	if err == nil || !strings.Contains(err.Error(), "no /s/<token>") {
		t.Errorf("got err %v, want missing-link mention", err)
	}
}

func TestParseLibrary_noBooksIsActionable(t *testing.T) {
	// Stream with valid shape but empty libraryBooks array.
	nodes := []any{
		map[string]any{"_1": 2}, // root
		"loaderData",
		map[string]any{"_3": 4},
		"routes/library+/books/route",
		map[string]any{"_5": 6},
		"libraryBooks",
		[]any{}, // empty
	}
	jsonBytes, _ := json.Marshal(nodes)
	jsEscaped := strings.ReplaceAll(string(jsonBytes), `"`, `\"`)
	html := []byte(`<script>window.__reactRouterContext.streamController.enqueue("` + jsEscaped + `")</script>`)

	_, err := parseLibrary(html)
	if err == nil || !strings.Contains(err.Error(), "libraryBooks") {
		t.Errorf("got err %v, want libraryBooks mention", err)
	}
}
