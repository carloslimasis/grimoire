package humblebundle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/carloslimasis/grimoire/internal/platform"
)

func TestParseOrder(t *testing.T) {
	order := humbleOrder{
		Subproducts: []humbleSubproduct{
			{
				MachineName: "learning_go",
				HumanName:   "Learning Go",
				Downloads: []humbleDownload{{
					Platform: "ebook",
					DownloadStruct: []humbleDownloadDS{
						{Name: "EPUB"},
						{Name: "PDF"},
						{Name: "PDF (HD)"}, // normalised → pdf, deduped
					},
				}},
			},
			{
				MachineName: "supplements",
				HumanName:   "Supplementary Files",
				Downloads: []humbleDownload{{
					Platform:       "video", // non-ebook → skipped
					DownloadStruct: []humbleDownloadDS{{Name: "MP4"}},
				}},
			},
			{
				MachineName: "go_essentials",
				HumanName:   "Go Essentials",
				Downloads: []humbleDownload{{
					Platform:       "ebook",
					DownloadStruct: []humbleDownloadDS{{Name: "EPUB"}},
				}},
			},
		},
	}

	books := parseOrder("ORDERKEY", &order)
	if len(books) != 2 {
		t.Fatalf("got %d books, want 2 (video subproduct must be filtered out)", len(books))
	}

	first := books[0]
	if first.Title != "Learning Go" || first.Platform != "humble-bundle" {
		t.Errorf("first book metadata wrong: %+v", first)
	}
	if first.ID != "ORDERKEY:learning_go" {
		t.Errorf("ID = %q, want ORDERKEY:learning_go", first.ID)
	}
	sort.Strings(first.Formats)
	wantFormats := []string{"epub", "pdf"}
	if !equalStrings(first.Formats, wantFormats) {
		t.Errorf("formats = %v, want %v (PDF and PDF (HD) must dedupe)", first.Formats, wantFormats)
	}

	if books[1].Title != "Go Essentials" {
		t.Errorf("second book title = %q, want Go Essentials", books[1].Title)
	}
}

func TestParseOrder_emptyForNonEbookOnly(t *testing.T) {
	order := humbleOrder{
		Subproducts: []humbleSubproduct{{
			MachineName: "music",
			HumanName:   "Soundtrack",
			Downloads: []humbleDownload{{
				Platform:       "audio",
				DownloadStruct: []humbleDownloadDS{{Name: "FLAC"}},
			}},
		}},
	}
	if books := parseOrder("k", &order); len(books) != 0 {
		t.Errorf("expected 0 books, got %d: %+v", len(books), books)
	}
}

// TestNew_rejectsEmptyCookie covers the only piece of New() that has logic;
// the rest is HTTP client wiring.
func TestNew_rejectsEmptyCookie(t *testing.T) {
	_, err := New([]string{"k1"}, "")
	if err == nil {
		t.Fatal("expected error for empty session cookie")
	}
	if !strings.Contains(err.Error(), "session_cookie") {
		t.Errorf("error %q should mention session_cookie", err)
	}
}

// TestJSONShape catches accidental edits to the humbleOrder schema by parsing
// a literal API-shaped JSON blob.
func TestJSONShape(t *testing.T) {
	raw := `{
		"gamekey": "ORDERKEY",
		"subproducts": [{
			"machine_name": "learning_go",
			"human_name": "Learning Go",
			"downloads": [{
				"machine_name": "ebook",
				"platform": "ebook",
				"download_struct": [
					{"name": "EPUB", "human_size": "5.0 MB", "url": {"web": "https://cdn.example/learning.epub"}}
				]
			}]
		}]
	}`
	var o humbleOrder
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		t.Fatalf("schema regressed: %v", err)
	}
	books := parseOrder("ORDERKEY", &o)
	if len(books) != 1 || books[0].Title != "Learning Go" || books[0].Formats[0] != "epub" {
		t.Errorf("unexpected parse result: %+v", books)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// withOrderAPI swaps the package-level orderAPIURL for the duration of a test
// and points it at the given httptest URL pattern (must contain %s for the key).
func withOrderAPI(t *testing.T, pattern string) {
	t.Helper()
	original := orderAPIURL
	orderAPIURL = pattern
	t.Cleanup(func() { orderAPIURL = original })
}

// orderFixtureWithBase returns an order JSON whose download URLs point at
// the given test-server base, so an httptest server can serve both the order
// API and the file bodies.
func orderFixtureWithBase(base string) string {
	return `{
  "gamekey": "ORDERKEY",
  "subproducts": [{
    "machine_name": "learning_go",
    "human_name": "Learning Go",
    "downloads": [{
      "machine_name": "ebook",
      "platform": "ebook",
      "download_struct": [
        {"name": "EPUB", "url": {"web": "` + base + `/files/learning.epub"}},
        {"name": "PDF",  "url": {"web": "` + base + `/files/learning.pdf"}}
      ]
    }]
  }]
}`
}

func TestBooks_httpHappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/order/ORDERKEY" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"gamekey\":\"ORDERKEY\",\"subproducts\":[" +
			"{\"machine_name\":\"learning_go\",\"human_name\":\"Learning Go\"," +
			"\"downloads\":[{\"platform\":\"ebook\",\"download_struct\":[" +
			"{\"name\":\"EPUB\",\"url\":{\"web\":\"http://example/x.epub\"}}]}]}]}"))
	}))
	t.Cleanup(srv.Close)

	withOrderAPI(t, srv.URL+"/api/v1/order/%s")

	hb, err := New([]string{"ORDERKEY"}, "session-cookie")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	books, err := hb.Books(context.Background())
	if err != nil {
		t.Fatalf("Books: %v", err)
	}
	if len(books) != 1 || books[0].Title != "Learning Go" {
		t.Fatalf("unexpected books: %+v", books)
	}
	if books[0].ID != "ORDERKEY:learning_go" {
		t.Errorf("ID = %q, want ORDERKEY:learning_go", books[0].ID)
	}
}

func TestBooks_401SurfacesActionableError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	withOrderAPI(t, srv.URL+"/api/v1/order/%s")
	hb, err := New([]string{"k"}, "stale-cookie")
	if err != nil {
		t.Fatal(err)
	}
	_, err = hb.Books(context.Background())
	if err == nil {
		t.Fatal("expected 401 to surface as error")
	}
	if !strings.Contains(err.Error(), "session_cookie") {
		t.Errorf("error %q must tell the user to refresh their session cookie", err)
	}
}

func TestBooks_non200Non401(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	withOrderAPI(t, srv.URL+"/api/v1/order/%s")
	hb, _ := New([]string{"k"}, "cookie")
	_, err := hb.Books(context.Background())
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("got err %v, want 500 mention", err)
	}
}

func TestBooks_malformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{not json"))
	}))
	t.Cleanup(srv.Close)

	withOrderAPI(t, srv.URL+"/api/v1/order/%s")
	hb, _ := New([]string{"k"}, "cookie")
	_, err := hb.Books(context.Background())
	if err == nil || !strings.Contains(err.Error(), "decoding") {
		t.Errorf("got err %v, want decoding error", err)
	}
}

func TestBooks_sessionCookieSent(t *testing.T) {
	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("_simpleauth_sess")
		if err == nil {
			gotCookie = c.Value
		}
		_, _ = w.Write([]byte(`{"subproducts":[]}`))
	}))
	t.Cleanup(srv.Close)

	withOrderAPI(t, srv.URL+"/api/v1/order/%s")
	// The cookie jar is keyed by host, so we also override hbHost so the jar
	// associates the cookie with the test server (rather than the real
	// humblebundle.com host).
	origHost := hbHost
	hbHost = srv.URL
	t.Cleanup(func() { hbHost = origHost })

	hb, _ := New([]string{"k"}, "the-real-cookie")
	if _, err := hb.Books(context.Background()); err != nil {
		t.Fatalf("Books: %v", err)
	}
	if gotCookie != "the-real-cookie" {
		t.Errorf("server saw cookie %q, want %q", gotCookie, "the-real-cookie")
	}
}

func TestDownload_httpEndToEnd(t *testing.T) {
	const body = "ebook bytes here"
	mux := http.NewServeMux()
	mux.HandleFunc("/files/learning.epub", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	})
	var base string
	mux.HandleFunc("/api/v1/order/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(orderFixtureWithBase(base)))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL

	withOrderAPI(t, srv.URL+"/api/v1/order/%s")

	hb, err := New([]string{"ORDERKEY"}, "cookie")
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "learning.epub")
	book := platform.Book{ID: "ORDERKEY:learning_go", Title: "Learning Go"}
	if err := hb.Download(context.Background(), book, "epub", dest); err != nil {
		t.Fatalf("Download: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Errorf("body = %q, want %q", got, body)
	}
}

func TestDownload_invalidBookID(t *testing.T) {
	hb, _ := New([]string{"k"}, "cookie")
	err := hb.Download(context.Background(), platform.Book{ID: "no-colon"}, "epub", "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), "invalid book ID") {
		t.Errorf("got err %v, want invalid book ID", err)
	}
}

func TestDownload_formatNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"subproducts":[{"machine_name":"x","human_name":"X",` +
			`"downloads":[{"platform":"ebook","download_struct":[{"name":"EPUB","url":{"web":"http://x"}}]}]}]}`))
	}))
	t.Cleanup(srv.Close)
	withOrderAPI(t, srv.URL+"/api/v1/order/%s")

	hb, _ := New([]string{"k"}, "cookie")
	err := hb.Download(context.Background(), platform.Book{ID: "k:x", Title: "X"}, "pdf", "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), "no pdf download") {
		t.Errorf("got err %v, want no pdf download error", err)
	}
}
