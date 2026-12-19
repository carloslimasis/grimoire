package humblebundle

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/carloslimasis/grimoire/internal/platform"
)

const testCookie = "ory_session_abc123=session-value"

// --- fixtures ---------------------------------------------------------------

// flightRow renders one "<id>:<json>" flight row.
func flightRow(t *testing.T, id string, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return id + ":" + string(b) + "\n"
}

// htmlPage embeds a flight payload in HTML the way Next.js does: split into
// several self.__next_f.push calls, each a JSON-escaped string. extra is
// appended raw (e.g. <script src> tags pointing at chunks).
func htmlPage(t *testing.T, payload, extra string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><head>" + extra + "</head><body>")
	b.WriteString(`<script>self.__next_f.push([0])</script>`)
	half := len(payload) / 2
	for _, part := range []string{payload[:half], payload[half:]} {
		lit, _ := json.Marshal(part)
		b.WriteString(`<script>self.__next_f.push([1,` + string(lit) + `])</script>`)
	}
	b.WriteString("</body></html>")
	return b.String()
}

func libraryPayload(t *testing.T, ids ...string) string {
	items := make([]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, map[string]any{"id": id, "title": "Bundle " + id, "type": "bundle"})
	}
	return `1:I["123",["static/chunks/x.js"],"Library"]` + "\n" +
		flightRow(t, "2", []any{"$", "div", nil, map[string]any{"bundleItems": items}})
}

// ebookEntitlement is a DRM-free product with ebook files at the given
// relative paths (format name → path).
func ebookEntitlement(id, title string, files map[string]string) map[string]any {
	ds := make([]any, 0, len(files))
	for name, path := range files {
		ds = append(ds, map[string]any{"name": name, "fileSize": 1024.0, "md5": "x", "url": map[string]any{"web": path}})
	}
	return map[string]any{
		"type": "download_drm_free", "id": id, "title": title,
		// Real shape: key is the machine name, platform says what it is.
		"downloads": []any{map[string]any{"key": id + "_ebook", "platform": "ebook", "downloadStruct": ds}},
	}
}

func signedWrapper(productID string, urls map[string]string) map[string]any {
	byPath := map[string]any{}
	for k, v := range urls {
		byPath[k] = v
	}
	return map[string]any{
		"subproductMachineName": productID,
		"signedUrls":            map[string]any{productID: map[string]any{"ebook": byPath}},
	}
}

func purchasePage(t *testing.T, title string, entitlements []any, extra string) string {
	item := map[string]any{"userLibraryItem": map[string]any{
		"title":        title,
		"entitlements": map[string]any{"downloads": entitlements, "keys": []any{}},
	}}
	return htmlPage(t, flightRow(t, "5", []any{"$", "main", nil, item}), extra)
}

// newTestHB repoints the package at srv and builds a client.
func newTestHB(t *testing.T, srv *httptest.Server) *HumbleBundle {
	t.Helper()
	origHost, origDelay := hbHost, pageDelay
	hbHost, pageDelay = srv.URL, 0
	t.Cleanup(func() { hbHost, pageDelay = origHost, origDelay })
	hb, err := New(testCookie)
	if err != nil {
		t.Fatal(err)
	}
	return hb
}

// --- New --------------------------------------------------------------------

func TestNew_rejectsEmptyCookie(t *testing.T) {
	_, err := New("  ")
	if err == nil || !strings.Contains(err.Error(), "session_cookie is empty") {
		t.Errorf("err = %v, want empty-cookie error", err)
	}
}

func TestNew_rejectsBareValue(t *testing.T) {
	// A bare value is the old _simpleauth_sess shape; the new cookie's name
	// varies per account, so it has to be pasted with its name.
	_, err := New("just-a-value")
	if err == nil || !strings.Contains(err.Error(), "ory_session_") {
		t.Errorf("err = %v, want a hint about ory_session_", err)
	}
}

func TestCheckCookieShape(t *testing.T) {
	tests := []struct {
		in      string
		wantErr string // substring; "" means valid
	}{
		{"ory_session_abc=v", ""},
		{"  ory_session_abc = v ", ""},
		{"csrf=1; ory_session_abc=v; other=2", ""},
		// The value alone, ending in base64 padding: looks like name=value
		// but has no name. This is the real-world mistake that motivated
		// the check.
		{"MTc5NzY4MjYxOXxqREFzMHZOZTBY=", "missing the cookie name"},
		{"just-a-value", "missing the cookie name"},
		{"ory_session_abc=", "no value"},
		{"_simpleauth_sess=old", "_simpleauth_sess"},
	}
	for _, tt := range tests {
		err := CheckCookieShape(tt.in)
		switch {
		case tt.wantErr == "" && err != nil:
			t.Errorf("%q: unexpected error %v", tt.in, err)
		case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
			t.Errorf("%q: err = %v, want it to mention %q", tt.in, err, tt.wantErr)
		}
	}
}

// --- flight decoding --------------------------------------------------------

func TestExtractNextPayload_concatenatesAndUnescapes(t *testing.T) {
	payload := "0:{\"a\":\"quote \\\" and é\"}\n1:T5,hello"
	got := extractNextPayload(htmlPage(t, payload, ""))
	if got != payload {
		t.Errorf("payload = %q, want %q", got, payload)
	}
}

func TestParseFlight(t *testing.T) {
	payload := `0:["$","div",null,{"x":"$undefined"}]` + "\n" +
		`1:I["123",["chunk.js"],"Mod"]` + "\n" + // module ref, not JSON: skipped
		"2:T5,ab\ncd" + // text row, byte length in hex, no trailing newline
		`3:{"k":1}`
	got := parseFlight(payload)
	want := []any{
		[]any{"$", "div", nil, map[string]any{"x": nil}},
		"ab\ncd",
		map[string]any{"k": 1.0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseFlight = %#v\nwant %#v", got, want)
	}
}

// --- parsePurchase ----------------------------------------------------------

func TestParsePurchase_keepsOnlyEbooks(t *testing.T) {
	item := map[string]any{"entitlements": map[string]any{"downloads": []any{
		ebookEntitlement("learning_go", "Learning Go", map[string]string{"EPUB": "lg.epub", "PDF": "lg.pdf", "MOBI": "lg.mobi"}),
		// Variant + plain PDF: the plain one wins regardless of order.
		ebookEntitlement("hd_book", "HD Book", map[string]string{"PDF (HD)": "hd-hd.pdf", "PDF": "hd.pdf"}),
		// Only a variant: still a pdf.
		ebookEntitlement("only_hd", "Only HD", map[string]string{"PDF (HD)": "only-hd.pdf"}),
		// A soundtrack: platform "audio", not "ebook".
		map[string]any{"type": "download_drm_free", "id": "ost", "title": "OST", "downloads": []any{
			map[string]any{"key": "ost_soundtrack", "platform": "audio", "downloadStruct": []any{map[string]any{"name": "MP3", "url": map[string]any{"web": "ost.zip"}}}},
		}},
		// The older fixture shape (key "ebook", no platform) still counts.
		map[string]any{"type": "download_drm_free", "id": "legacy", "title": "Legacy Shape", "downloads": []any{
			map[string]any{"key": "ebook", "downloadStruct": []any{map[string]any{"name": "EPUB", "url": map[string]any{"web": "legacy.epub"}}}},
		}},
		// Humble's file-less placeholder.
		map[string]any{"type": "download_drm_free", "id": "empty", "title": "No Content"},
		// Not DRM-free (e.g. a Steam key entitlement).
		map[string]any{"type": "key", "id": "game", "title": "Game"},
	}}}

	got := parsePurchase("BUNDLE1", item)
	byID := map[string]*product{}
	for _, p := range got {
		byID[p.id] = p
	}
	if len(got) != 4 {
		t.Fatalf("got %d products, want 4: %+v", len(got), byID)
	}
	lg := byID["learning_go"]
	if lg == nil || lg.title != "Learning Go" || lg.bundleID != "BUNDLE1" {
		t.Fatalf("learning_go = %+v", lg)
	}
	if b := lg.book(); !reflect.DeepEqual(b.Formats, []string{"epub", "pdf", "mobi"}) || b.ID != "BUNDLE1:learning_go" || b.Platform != "humble-bundle" {
		t.Errorf("book = %+v", b)
	}
	if got := byID["hd_book"].files["pdf"]; got != "hd.pdf" {
		t.Errorf("hd_book pdf = %q, want the plain hd.pdf over the (HD) variant", got)
	}
	if got := byID["only_hd"].files["pdf"]; got != "only-hd.pdf" {
		t.Errorf("only_hd pdf = %q", got)
	}
}

func TestParsePurchase_readsInlineSignedURLs(t *testing.T) {
	ent := ebookEntitlement("p1", "P1", map[string]string{"EPUB": "p1.epub"})
	ent["signedUrls"] = signedWrapper("p1", map[string]string{"p1.epub": "https://cdn/p1.epub?sig"})
	got := parsePurchase("B", map[string]any{"entitlements": map[string]any{"downloads": []any{ent}}})
	if len(got) != 1 || got[0].signed["p1.epub"] != "https://cdn/p1.epub?sig" {
		t.Fatalf("products = %+v", got)
	}
}

// --- Books ------------------------------------------------------------------

func TestBooks_listsLibraryAndSkipsUnreadablePurchase(t *testing.T) {
	var libCookie, libRSC string
	mux := http.NewServeMux()
	mux.HandleFunc("/home/library", func(w http.ResponseWriter, r *http.Request) {
		libCookie, libRSC = r.Header.Get("Cookie"), r.Header.Get("RSC")
		_, _ = io.WriteString(w, libraryPayload(t, "AAA", "BBB", "BROKEN"))
	})
	mux.HandleFunc("/home/library/AAA", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, purchasePage(t, "Bundle A", []any{
			ebookEntitlement("learning_go", "Learning Go", map[string]string{"EPUB": "lg.epub"}),
		}, ""))
	})
	mux.HandleFunc("/home/library/BBB", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, purchasePage(t, "Bundle B", []any{
			ebookEntitlement("rust", "Rust in Action", map[string]string{"PDF": "r.pdf"}),
		}, ""))
	})
	mux.HandleFunc("/home/library/BROKEN", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "<html>no flight payload</html>")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	books, err := newTestHB(t, srv).Books(context.Background())
	if err != nil {
		t.Fatalf("Books: %v", err)
	}
	if libCookie != testCookie {
		t.Errorf("library Cookie = %q, want %q sent verbatim", libCookie, testCookie)
	}
	if libRSC != "1" {
		t.Errorf("library RSC header = %q, want 1", libRSC)
	}
	want := []platform.Book{
		{Title: "Learning Go", Formats: []string{"epub"}, Platform: "humble-bundle", ID: "AAA:learning_go"},
		{Title: "Rust in Action", Formats: []string{"pdf"}, Platform: "humble-bundle", ID: "BBB:rust"},
	}
	if !reflect.DeepEqual(books, want) {
		t.Errorf("books = %+v\nwant %+v", books, want)
	}
}

func TestBooks_guestPayloadIsExpiredSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `0:{"logged_in":false}`+"\n")
	}))
	t.Cleanup(srv.Close)
	_, err := newTestHB(t, srv).Books(context.Background())
	if !errors.Is(err, errSessionExpired) {
		t.Errorf("err = %v, want errSessionExpired", err)
	}
}

func TestBooks_loginRedirectIsExpiredSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login?goto=%2Fhome%2Flibrary", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	_, err := newTestHB(t, srv).Books(context.Background())
	if !errors.Is(err, errSessionExpired) {
		t.Errorf("err = %v, want errSessionExpired", err)
	}
}

func TestBooks_allPurchasesUnreadableMeansSiteChanged(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/home/library", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, libraryPayload(t, "AAA", "BBB"))
	})
	mux.HandleFunc("/home/library/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "<html></html>")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	_, err := newTestHB(t, srv).Books(context.Background())
	if err == nil || !strings.Contains(err.Error(), "site may have changed") {
		t.Errorf("err = %v, want a site-changed error", err)
	}
}

func TestBooks_serverErrorOnLibrary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	_, err := newTestHB(t, srv).Books(context.Background())
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("err = %v, want a 500 mention", err)
	}
}

// --- Download ---------------------------------------------------------------

// cdnHandler serves body for any /cdn/ path and records whether the request
// carried a cookie (it must not: signed URLs need none).
func cdnHandler(body string, sawCookie *atomic.Bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			sawCookie.Store(true)
		}
		if r.URL.Query().Get("sig") == "" {
			http.Error(w, "unsigned", http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, body)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDownload_inlineSignedURL(t *testing.T) {
	var sawCookie atomic.Bool
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/cdn/", cdnHandler("epub bytes", &sawCookie))
	mux.HandleFunc("/home/library/AAA", func(w http.ResponseWriter, r *http.Request) {
		ent := ebookEntitlement("lg", "Learning Go", map[string]string{"EPUB": "lg.epub"})
		ent["signedUrls"] = signedWrapper("lg", map[string]string{"lg.epub": base + "/cdn/lg.epub?sig=1"})
		_, _ = io.WriteString(w, purchasePage(t, "A", []any{ent}, ""))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL

	hb := newTestHB(t, srv)
	dest := filepath.Join(t.TempDir(), "lg.epub")
	// No Books call first: Download reads the purchase itself.
	if err := hb.Download(context.Background(), platform.Book{ID: "AAA:lg", Title: "Learning Go"}, "epub", dest); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got := readFile(t, dest); got != "epub bytes" {
		t.Errorf("file = %q", got)
	}
	if sawCookie.Load() {
		t.Error("the CDN download carried the session cookie; it must not")
	}
}

func TestDownload_signedURLFromProductPage(t *testing.T) {
	var sawCookie atomic.Bool
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/cdn/", cdnHandler("pdf bytes", &sawCookie))
	mux.HandleFunc("/home/library/AAA", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, purchasePage(t, "A", []any{
			ebookEntitlement("rust", "Rust", map[string]string{"PDF": "rust.pdf"}),
		}, ""))
	})
	mux.HandleFunc("/home/library/content/rust", func(w http.ResponseWriter, r *http.Request) {
		payload := flightRow(t, "7", map[string]any{"product": map[string]any{
			"signedUrls": signedWrapper("rust", map[string]string{"rust.pdf": base + "/cdn/rust.pdf?sig=2"}),
		}})
		_, _ = io.WriteString(w, htmlPage(t, payload, ""))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL

	dest := filepath.Join(t.TempDir(), "rust.pdf")
	if err := newTestHB(t, srv).Download(context.Background(), platform.Book{ID: "AAA:rust", Title: "Rust"}, "pdf", dest); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got := readFile(t, dest); got != "pdf bytes" {
		t.Errorf("file = %q", got)
	}
}

func TestDownload_signedURLFromServerAction(t *testing.T) {
	const actionID = "7f3a9c0d1e2b4f5a6c7d8e9f0a1b2c3d4e5f6a7b8c"
	var sawCookie atomic.Bool
	var chunkFetches, actionCalls atomic.Int32
	var base string
	mux := http.NewServeMux()
	mux.HandleFunc("/cdn/", cdnHandler("signed bytes", &sawCookie))
	mux.HandleFunc("/_next/static/chunks/app/other.js", func(w http.ResponseWriter, r *http.Request) {
		chunkFetches.Add(1)
		_, _ = io.WriteString(w, `(0,a.createServerReference)("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",a.callServer,void 0,a.findSourceMapURL,"recordDownload")`)
	})
	mux.HandleFunc("/_next/static/chunks/app/page-123.js", func(w http.ResponseWriter, r *http.Request) {
		chunkFetches.Add(1)
		_, _ = io.WriteString(w, `var x=(0,s.createServerReference)("`+actionID+`",s.callServer,void 0,s.findSourceMapURL,"getSignedUrlsForEntitlements");`)
	})
	mux.HandleFunc("/home/library/content/", http.NotFound)
	mux.HandleFunc("/home/library/AAA", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			actionCalls.Add(1)
			body, _ := io.ReadAll(r.Body)
			if r.Header.Get("Next-Action") != actionID {
				http.Error(w, "bad action "+r.Header.Get("Next-Action"), http.StatusBadRequest)
				return
			}
			if r.Header.Get("Cookie") != testCookie || r.Header.Get("Next-Router-State-Tree") == "" {
				http.Error(w, "missing headers", http.StatusBadRequest)
				return
			}
			var args [][]string
			if err := json.Unmarshal(body, &args); err != nil || len(args) != 1 || len(args[0]) != 1 {
				http.Error(w, "bad body "+string(body), http.StatusBadRequest)
				return
			}
			id := args[0][0]
			_, _ = io.WriteString(w, `0:{"a":"$@1","f":"","b":"build"}`+"\n"+
				flightRow(t, "1", signedWrapper(id, map[string]string{id + ".epub": base + "/cdn/" + id + ".epub?sig=3"})))
			return
		}
		chunks := `<script src="/_next/static/chunks/app/other.js" async></script>` +
			`<script src="/_next/static/chunks/app/page-123.js" async></script>`
		_, _ = io.WriteString(w, purchasePage(t, "A", []any{
			ebookEntitlement("one", "One", map[string]string{"EPUB": "one.epub"}),
			ebookEntitlement("two", "Two", map[string]string{"EPUB": "two.epub"}),
		}, chunks))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL

	hb := newTestHB(t, srv)
	dir := t.TempDir()
	for _, id := range []string{"one", "two"} {
		dest := filepath.Join(dir, id+".epub")
		if err := hb.Download(context.Background(), platform.Book{ID: "AAA:" + id, Title: id}, "epub", dest); err != nil {
			t.Fatalf("Download %s: %v", id, err)
		}
		if got := readFile(t, dest); got != "signed bytes" {
			t.Errorf("%s file = %q", id, got)
		}
	}
	if n := actionCalls.Load(); n != 2 {
		t.Errorf("server action called %d times, want 2 (once per product)", n)
	}
	if n := chunkFetches.Load(); n != 2 {
		t.Errorf("fetched chunks %d times, want 2: the action ID is looked up once per run", n)
	}
	if sawCookie.Load() {
		t.Error("the CDN download carried the session cookie; it must not")
	}
}

func TestDownload_noSignedURLAnywhere(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/home/library/content/", http.NotFound)
	mux.HandleFunc("/home/library/AAA", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, purchasePage(t, "A", []any{
			ebookEntitlement("lg", "Learning Go", map[string]string{"EPUB": "lg.epub"}),
		}, ""))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	err := newTestHB(t, srv).Download(context.Background(), platform.Book{ID: "AAA:lg", Title: "Learning Go"}, "epub", filepath.Join(t.TempDir(), "x"))
	if err == nil || !strings.Contains(err.Error(), "signed download link") {
		t.Errorf("err = %v, want a signed-link error", err)
	}
}

func TestDownload_failureDropsSignedCache(t *testing.T) {
	var base string
	mux := http.NewServeMux()
	mux.HandleFunc("/cdn/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "expired", http.StatusForbidden)
	})
	mux.HandleFunc("/home/library/AAA", func(w http.ResponseWriter, r *http.Request) {
		ent := ebookEntitlement("lg", "Learning Go", map[string]string{"EPUB": "lg.epub"})
		ent["signedUrls"] = signedWrapper("lg", map[string]string{"lg.epub": base + "/cdn/lg.epub?sig=old"})
		_, _ = io.WriteString(w, purchasePage(t, "A", []any{ent}, ""))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL

	hb := newTestHB(t, srv)
	err := hb.Download(context.Background(), platform.Book{ID: "AAA:lg", Title: "Learning Go"}, "epub", filepath.Join(t.TempDir(), "x"))
	if err == nil {
		t.Fatal("want an error from the 403")
	}
	if _, ok := hb.signed["AAA:lg"]; ok {
		t.Error("signed URL still cached after a failed download; a retry would reuse the expired link")
	}
}

func TestDownload_formatNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, purchasePage(t, "A", []any{
			ebookEntitlement("lg", "Learning Go", map[string]string{"EPUB": "lg.epub"}),
		}, ""))
	}))
	t.Cleanup(srv.Close)
	err := newTestHB(t, srv).Download(context.Background(), platform.Book{ID: "AAA:lg", Title: "Learning Go"}, "pdf", "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), "no pdf download") {
		t.Errorf("err = %v, want no pdf download", err)
	}
}

func TestDownload_invalidBookID(t *testing.T) {
	hb, err := New(testCookie)
	if err != nil {
		t.Fatal(err)
	}
	err = hb.Download(context.Background(), platform.Book{ID: "no-colon"}, "epub", "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), "invalid book ID") {
		t.Errorf("err = %v, want invalid book ID", err)
	}
}

func TestRouterStateTree_referencesPurchase(t *testing.T) {
	tree, err := routerStateTree("AAA")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tree, "AAA") || !strings.Contains(tree, "__PAGE__") {
		t.Errorf("tree = %s", tree)
	}
}
