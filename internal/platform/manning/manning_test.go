package manning

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/carloslimasis/grimoire/internal/platform"
	"golang.org/x/net/html"
)

const dashboardFixture = `
<tr class="license-row" is-meap="true">
	<td>
		<div class="product-title">100 Go Mistakes and How to Avoid Them</div>
		<div class="meap-last-updated">last update: 2025-04-12</div>
		<a href="/dashboard/download?productId=999&downloadFormat=PDF">PDF</a>
		<a href="/dashboard/download?productId=999&downloadFormat=EPUB">EPUB</a>
		<a href="/dashboard/download?productId=999&downloadFormat=KINDLE">Kindle</a>
	</td>
</tr>
<tr class="license-row" is-meap="false">
	<td>
		<div class="product-title">The Tao of Microservices</div>
		<a href="/dashboard/download?productId=42&downloadFormat=EPUB">EPUB</a>
	</td>
</tr>
<tr class="license-row">
	<td>
		<div class="product-title">Cancelled MEAP</div>
		<div class="meap-cancelled">This MEAP has been cancelled.</div>
		<a href="/dashboard/download?productId=7&downloadFormat=PDF">PDF</a>
	</td>
</tr>
<tr class="license-row">
	<td>
		<!-- no product-title, should be skipped -->
		<a href="/dashboard/download?productId=8&downloadFormat=PDF">PDF</a>
	</td>
</tr>
`

func TestParseBooks(t *testing.T) {
	wrapped := "<table><tbody>" + dashboardFixture + "</tbody></table>"
	books, err := parseBooks(strings.NewReader(wrapped))
	if err != nil {
		t.Fatalf("parseBooks error: %v", err)
	}

	if len(books) != 2 {
		t.Fatalf("got %d books, want 2 (cancelled and missing-title rows must be skipped); books=%+v", len(books), books)
	}

	// Index by title for order-independent assertions.
	byTitle := map[string]int{}
	for i, b := range books {
		byTitle[b.Title] = i
	}

	first, ok := byTitle["100 Go Mistakes and How to Avoid Them"]
	if !ok {
		t.Fatalf("missing book '100 Go Mistakes'; got titles: %v", titles(books))
	}
	got := books[first]
	if got.ID != "999" {
		t.Errorf("ID = %q, want 999", got.ID)
	}
	// MEAP rows carry the "last update:" line as the Edition signal.
	if got.EditionSignal != "2025-04-12" {
		t.Errorf("EditionSignal = %q, want %q", got.EditionSignal, "2025-04-12")
	}
	sort.Strings(got.Formats)
	want := []string{"epub", "mobi", "pdf"} // KINDLE is normalised to mobi
	if !equalStringSlices(got.Formats, want) {
		t.Errorf("Formats = %v, want %v", got.Formats, want)
	}

	second, ok := byTitle["The Tao of Microservices"]
	if !ok {
		t.Fatalf("missing book 'The Tao of Microservices'")
	}
	if got := books[second].Formats; len(got) != 1 || got[0] != "epub" {
		t.Errorf("Tao formats = %v, want [epub]", got)
	}
	// Non-MEAP rows have no last-update line, so the signal is empty and Sync
	// falls back to "skip if file exists" for them.
	if sig := books[second].EditionSignal; sig != "" {
		t.Errorf("non-MEAP EditionSignal = %q, want empty", sig)
	}
}

func TestInputValue(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`
		<form>
			<input type="hidden" name="execution" value="exec-token-123"/>
			<input type="hidden" name="lt" value="legacy-token"/>
		</form>`))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}

	if v := inputValue(doc, "execution"); v != "exec-token-123" {
		t.Errorf("inputValue(execution) = %q, want %q", v, "exec-token-123")
	}
	if v := inputValue(doc, "lt"); v != "legacy-token" {
		t.Errorf("inputValue(lt) = %q, want %q", v, "legacy-token")
	}
	if v := inputValue(doc, "missing"); v != "" {
		t.Errorf("inputValue(missing) = %q, want empty", v)
	}
}

func TestHasClass(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`<div class="a license-row b"></div>`))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	div := findFirst(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "div"
	})
	if div == nil {
		t.Fatal("could not locate the test div")
	}
	if !hasClass(div, "license-row") {
		t.Error("expected hasClass(license-row) = true")
	}
	if hasClass(div, "row") {
		t.Error("partial class names must not match (got 'row' matching 'license-row')")
	}
}

func titles(books []platform.Book) []string {
	out := make([]string, len(books))
	for i, b := range books {
		out[i] = b.Title
	}
	return out
}

func equalStringSlices(a, b []string) bool {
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

// withURLs swaps the package-level Manning URLs for the duration of a test.
func withURLs(t *testing.T, cas, dashboard, licenses, dl string) {
	t.Helper()
	oCAS, oDash, oLic, oDL := casLoginURL, dashboardURL, licensesURL, downloadURL
	casLoginURL, dashboardURL, licensesURL, downloadURL = cas, dashboard, licenses, dl
	t.Cleanup(func() {
		casLoginURL, dashboardURL, licensesURL, downloadURL = oCAS, oDash, oLic, oDL
	})
}

const casLoginPage = `<html><body>
<form id="fm1" method="post">
  <input type="hidden" name="execution" value="exec-token-123" />
  <input type="hidden" name="lt" value="lt-token-abc" />
  <input type="text" name="username" />
  <input type="password" name="password" />
</form></body></html>`

func TestNew_loginSuccessThenBooks(t *testing.T) {
	// Two servers: one stands in for login.manning.com (CAS), the other for
	// www.manning.com (service host that licensesURL lives on). Different
	// httptest ports → different hosts, so the "still on login host" check
	// can distinguish them.
	var lic *httptest.Server
	cas := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(casLoginPage))
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if r.FormValue("execution") != "exec-token-123" {
				http.Error(w, "missing execution", http.StatusBadRequest)
				return
			}
			if r.FormValue("username") != "alice@example.com" || r.FormValue("password") != "correct-pw" {
				// Failed login: keep the user on the CAS host (200, same host).
				_, _ = w.Write([]byte(casLoginPage))
				return
			}
			// Success: redirect to the service host (the licenses server).
			http.Redirect(w, r, lic.URL+"/login/cas", http.StatusFound)
		}
	}))
	t.Cleanup(cas.Close)

	lic = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/cas":
			// Post-login landing page, harmless body.
			_, _ = w.Write([]byte("welcome"))
		case "/dashboard/getLicensesAjax":
			_, _ = w.Write([]byte(dashboardFixture))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lic.Close)

	withURLs(t,
		cas.URL+"/cas/login",
		lic.URL+"/dashboard/index",
		lic.URL+"/dashboard/getLicensesAjax",
		lic.URL+"/dashboard/download",
	)

	m, err := New("alice@example.com", "correct-pw")
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	books, err := m.Books(context.Background())
	if err != nil {
		t.Fatalf("Books() error: %v", err)
	}
	// dashboardFixture has 2 valid books (the other rows are filtered out).
	if len(books) != 2 {
		t.Fatalf("got %d books, want 2", len(books))
	}
}

func TestNew_loginFailureWrongCreds(t *testing.T) {
	cas := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(casLoginPage))
			return
		}
		// Always treat as failure: re-serve the login page on the same host.
		_, _ = w.Write([]byte(casLoginPage))
	}))
	t.Cleanup(cas.Close)

	withURLs(t,
		cas.URL+"/cas/login",
		"http://unused", "http://unused", "http://unused",
	)
	_, err := New("alice@example.com", "wrong-pw")
	if err == nil {
		t.Fatal("expected login failure error")
	}
	if !strings.Contains(err.Error(), "login failed") {
		t.Errorf("error %q should mention login failed", err)
	}
}

func TestNew_missingExecutionToken(t *testing.T) {
	cas := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CAS login page without the execution input.
		_, _ = w.Write([]byte(`<html><body><form></form></body></html>`))
	}))
	t.Cleanup(cas.Close)

	withURLs(t, cas.URL+"/cas/login", "http://x", "http://x", "http://x")
	_, err := New("a", "b")
	if err == nil {
		t.Fatal("expected error when CAS form has no execution token")
	}
	if !strings.Contains(err.Error(), "execution token") {
		t.Errorf("error %q should mention execution token", err)
	}
}

func TestBooks_licensesNon200(t *testing.T) {
	// Drive Books() directly by constructing a Manning without going through
	// New(): bypass login by reusing the Manning struct with a stock client.
	m := &Manning{client: http.DefaultClient}

	lic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "auth required", http.StatusUnauthorized)
	}))
	t.Cleanup(lic.Close)

	withURLs(t, "http://x", "http://x", lic.URL, "http://x")
	_, err := m.Books(context.Background())
	if err == nil {
		t.Fatal("expected error for 401 licenses response")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error %q should mention 401", err)
	}
}

func TestDownload_unsupportedFormat(t *testing.T) {
	m := &Manning{client: http.DefaultClient}
	err := m.Download(context.Background(), platform.Book{ID: "1"}, "djvu", "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), "unsupported format") {
		t.Errorf("got err %v, want unsupported format error", err)
	}
}
