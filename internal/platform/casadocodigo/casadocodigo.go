package casadocodigo

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/platform"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// The library lives at /painel; after the Java EE server creates a session it
// rewrites all URLs to embed ;jsessionid=XXX. Opening the bare /painel URL
// starts a new unauthenticated session, so we capture the session URL from the
// login page and reuse it for subsequent navigation.
const (
	loginURL   = "https://biblioteca.casadocodigo.com.br/painel"
	libraryURL = "https://biblioteca.casadocodigo.com.br/painel"
)

// CasaDoCodigo stores the resolved library snapshot. The browser is launched,
// used for login and library scraping, and closed before New() returns. This
// matches the same pattern as Pragprog: never hold two Rod browsers concurrently,
// because they interfere with each other and lose their authentication state.
type CasaDoCodigo struct {
	books []platform.Book
}

func New(email, orderNumber string) (*CasaDoCodigo, error) {
	ui.Step("launching headless browser...")
	l := launcher.New().Headless(true).NoSandbox(true)
	u, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launching browser: %w", err)
	}
	defer l.Kill()

	ui.Step("connecting to browser...")
	browser := rod.New().ControlURL(u)
	if err := browser.Connect(); err != nil {
		return nil, fmt.Errorf("connecting to browser: %w", err)
	}
	defer browser.MustClose()

	ui.Step("logging in to Casa do Código...")
	sessionURL, err := loginOn(browser, email, orderNumber)
	if err != nil {
		return nil, fmt.Errorf("casa do codigo login: %w", err)
	}
	ui.Step("login successful")

	books, err := scrapeLibrary(browser, sessionURL)
	if err != nil {
		return nil, fmt.Errorf("casa do codigo library: %w", err)
	}
	return &CasaDoCodigo{books: books}, nil
}

func (c *CasaDoCodigo) Name() string { return "casa-do-codigo" }

func (c *CasaDoCodigo) Books(ctx context.Context) ([]platform.Book, error) {
	return c.books, nil
}

func (c *CasaDoCodigo) Download(ctx context.Context, book platform.Book, format, destPath string) error {
	u, ok := book.URLs[format]
	if !ok {
		return fmt.Errorf("no URL for format %q in book %q", format, book.Title)
	}
	s3URL, err := resolveS3URL(ctx, u)
	if err != nil {
		return err
	}
	return download.File(ctx, s3URL, destPath, nil)
}

func scrapeLibrary(browser *rod.Browser, sessionURL string) ([]platform.Book, error) {
	target := sessionURL
	if target == "" {
		target = libraryURL
	}

	ui.Step("opening library page...")
	page, err := browser.Page(proto.TargetCreateTarget{URL: target})
	if err != nil {
		return nil, fmt.Errorf("opening library page: %w", err)
	}
	defer page.MustClose()

	ui.Step("waiting for page to load...")
	if err := page.WaitLoad(); err != nil {
		return nil, fmt.Errorf("waiting for library page: %w", err)
	}
	// WaitLoad fires after the initial HTML/JS runs; the book list is fetched
	// via AJAX afterward. WaitRequestIdle waits for all XHR/fetch to settle.
	waitIdle := page.WaitRequestIdle(500*time.Millisecond, nil, nil, nil)
	waitIdle()

	if ui.Verbose {
		if html, err := page.HTML(); err == nil {
			dumpFile := filepath.Join(os.TempDir(), "casadocodigo-library.html")
			// 0600: authenticated library content in a shared temp dir.
			if writeErr := os.WriteFile(dumpFile, []byte(html), 0o600); writeErr == nil {
				ui.Step(fmt.Sprintf("page HTML dumped to %s", dumpFile))
			}
		}
	}

	// Get the base URL from the page itself (it carries the jsessionid) so that
	// relative hrefs resolve to authenticated absolute URLs.
	pageBase := target
	if info, err := page.Info(); err == nil && info.URL != "" {
		pageBase = info.URL
	}

	ui.Step("scanning for book links...")
	links, err := page.Elements("a[href]")
	if err != nil {
		return nil, fmt.Errorf("finding links: %w", err)
	}
	ui.Step(fmt.Sprintf("found %d total links, filtering by format...", len(links)))

	type bookEntry struct {
		formats []string
		urls    map[string]string
	}
	books := map[string]*bookEntry{}
	var order []string

	for _, link := range links {
		href, _ := link.Attribute("href")
		if href == nil {
			continue
		}
		lower := strings.ToLower(*href)

		var format string
		for _, f := range []string{"epub", "pdf", "mobi"} {
			// Require format as a path segment or file extension to avoid
			// false positives (e.g. "mobi" matching "/mobile/").
			if strings.Contains(lower, "/"+f+"/") ||
				strings.HasSuffix(lower, "/"+f) ||
				strings.HasSuffix(lower, "."+f) {
				format = f
				break
			}
		}
		if format == "" {
			continue
		}

		// Climb up the DOM to find the nearest title element.
		title, _ := link.Eval(`() => {
			let el = this;
			for (let i = 0; i < 6; i++) {
				el = el.parentElement;
				if (!el) break;
				const h = el.querySelector('h1,h2,h3,h4,strong,.title,.book-title');
				if (h) return h.textContent.trim();
			}
			return '';
		}`)

		t := ""
		if title != nil {
			t = strings.TrimSpace(title.Value.String())
		}
		if t == "" {
			// Fall back to link text if it looks like a title (not "PDF"/"EPUB").
			text, _ := link.Text()
			text = strings.TrimSpace(text)
			if len(text) > 5 && !isFormatLabel(text) {
				t = text
			}
		}
		if t == "" {
			continue
		}

		if _, exists := books[t]; !exists {
			books[t] = &bookEntry{urls: make(map[string]string)}
			order = append(order, t)
		}
		books[t].formats = appendUnique(books[t].formats, format)
		if _, hasURL := books[t].urls[format]; !hasURL {
			books[t].urls[format] = absoluteURL(pageBase, *href)
		}
	}

	result := make([]platform.Book, 0, len(order))
	for _, t := range order {
		result = append(result, platform.Book{
			Title:    t,
			Formats:  books[t].formats,
			Platform: "casa-do-codigo",
			URLs:     books[t].urls,
		})
	}
	ui.Step(fmt.Sprintf("parsed %d books from library page", len(result)))
	return result, nil
}

// resolveS3URL fetches a Casa do Código download URL and extracts the real
// file URL from the "Parabéns" HTML page. The server returns a 200 HTML page
// with a hidden <input id="linkDeDownload" value="s3-presigned-url"> instead
// of redirecting directly, relying on JavaScript to trigger the final download.
func resolveS3URL(ctx context.Context, downloadURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("building download request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetching download page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		// Server returned the file directly — no indirection.
		return downloadURL, nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading download page: %w", err)
	}

	s3URL := extractLinkDeDownload(string(body))
	if s3URL == "" {
		return "", fmt.Errorf("could not find linkDeDownload in download page")
	}
	return s3URL, nil
}

// extractLinkDeDownload finds the value of <input id="linkDeDownload" value="...">
// in the Casa do Código "Parabéns" confirmation page.
func extractLinkDeDownload(body string) string {
	_, after, found := strings.Cut(body, `id="linkDeDownload"`)
	if !found {
		return ""
	}
	_, after, found = strings.Cut(after, `value="`)
	if !found {
		return ""
	}
	value, _, found := strings.Cut(after, `"`)
	if !found {
		return ""
	}
	return value
}

// loginOn submits the credentials and returns the authenticated session URL
// (which contains ;jsessionid=) so subsequent navigation stays authenticated.
func loginOn(browser *rod.Browser, email, orderNumber string) (string, error) {
	ui.Step("opening login page...")
	page, err := browser.Page(proto.TargetCreateTarget{URL: loginURL})
	if err != nil {
		return "", fmt.Errorf("opening login page: %w", err)
	}
	defer page.Close()

	ui.Step("waiting for login page to load...")
	if err := page.WaitLoad(); err != nil {
		return "", fmt.Errorf("waiting for login page: %w", err)
	}

	emailSel := `input[type="email"], input[name="email"], input[name="login"]`
	passSel := `input[type="password"], input[name="senha"], input[name="password"]`
	submitSel := `input[type="submit"], button[type="submit"]`

	ui.Step("filling credentials...")
	emailEl, err := page.Element(emailSel)
	if err != nil {
		return "", fmt.Errorf("finding email field: %w", err)
	}
	if err := emailEl.Input(email); err != nil {
		return "", fmt.Errorf("filling email: %w", err)
	}

	passEl, err := page.Element(passSel)
	if err != nil {
		return "", fmt.Errorf("finding password field: %w", err)
	}
	if err := passEl.Input(orderNumber); err != nil {
		return "", fmt.Errorf("filling password: %w", err)
	}

	ui.Step("submitting login form...")
	submitEl, err := page.Element(submitSel)
	if err != nil {
		return "", fmt.Errorf("finding submit button: %w", err)
	}
	if err := submitEl.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return "", fmt.Errorf("clicking submit: %w", err)
	}

	// The site stays on /painel after login and removes the login form.
	// Capture the page URL (which contains ;jsessionid=) once login is confirmed.
	ui.Step("waiting for login to complete...")
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		hasPasswordField, _, _ := page.Has(`input[type="password"]`)
		if !hasPasswordField {
			if info, err := page.Info(); err == nil && info.URL != "" {
				ui.Step(fmt.Sprintf("session URL captured: %s", info.URL))
				return info.URL, nil
			}
			return "", nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "", fmt.Errorf("login timed out — check your Casa do Código email and order number")
}

func isFormatLabel(s string) bool {
	s = strings.ToLower(s)
	return s == "pdf" || s == "epub" || s == "mobi" || s == "download"
}

func appendUnique(slice []string, s string) []string {
	if slices.Contains(slice, s) {
		return slice
	}
	return append(slice, s)
}

func absoluteURL(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}
