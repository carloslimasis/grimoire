package manning

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/platform"
	"github.com/carloslimasis/grimoire/internal/ui"
	"golang.org/x/net/html"
)

// URLs are package-level vars (not consts) so tests can point them at an
// httptest.NewServer. Production code never mutates them.
var (
	casLoginURL  = "https://login.manning.com/cas/login?service=https://www.manning.com/login/cas"
	dashboardURL = "https://www.manning.com/dashboard/index"
	licensesURL  = "https://www.manning.com/dashboard/getLicensesAjax?isDropboxIntegrated=&order=purchaseDate&sort=desc&filter=all"
	downloadURL  = "https://www.manning.com/dashboard/download"
)

// formatParam maps our canonical format names to Manning's downloadFormat values.
var formatParam = map[string]string{
	"epub": "EPUB",
	"pdf":  "PDF",
	"mobi": "KINDLE",
}

type Manning struct {
	client *http.Client
}

func New(email, password string) (*Manning, error) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 10 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}
	m := &Manning{client: client}
	if err := m.login(email, password); err != nil {
		return nil, fmt.Errorf("manning login: %w", err)
	}
	return m, nil
}

func (m *Manning) Name() string { return "manning" }

func (m *Manning) Books(ctx context.Context) ([]platform.Book, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, licensesURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", dashboardURL)

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching licenses: %w", err)
	}
	defer resp.Body.Close()

	ui.Step(fmt.Sprintf("licenses response: %d %s", resp.StatusCode, resp.Request.URL))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("licenses endpoint returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading dashboard body: %w", err)
	}

	if ui.Verbose {
		dumpFile := filepath.Join(os.TempDir(), "manning-licenses.html")
		// 0600: the dump holds authenticated library content and lands in a
		// shared temp dir, so keep it readable only by the current user.
		if err := os.WriteFile(dumpFile, body, 0o600); err == nil {
			ui.Step(fmt.Sprintf("response dumped to %s", dumpFile))
		}
	}

	// getLicensesAjax returns a bare <tr> fragment; html.Parse drops <tr> outside
	// a table context per HTML5 spec, so we wrap before parsing.
	wrapped := "<table><tbody>" + string(body) + "</tbody></table>"
	return parseBooks(strings.NewReader(wrapped))
}

func (m *Manning) Download(ctx context.Context, book platform.Book, format, destPath string) error {
	param, ok := formatParam[strings.ToLower(format)]
	if !ok {
		return fmt.Errorf("unsupported format: %s", format)
	}
	u, _ := url.Parse(downloadURL)
	q := u.Query()
	q.Set("productId", book.ID)
	q.Set("downloadFormat", param)
	u.RawQuery = q.Encode()
	return download.File(ctx, u.String(), destPath, m.client)
}

func (m *Manning) login(email, password string) error {
	// login currently has no upstream context — the public manning.New keeps
	// its existing signature for backwards compatibility with sync.go. We
	// derive a Background context locally so the requests still propagate one
	// (noctx, cancellation hygiene) without changing the package API.
	ctx := context.Background()

	// Step 1: GET the CAS login page to extract lt and execution tokens.
	getReq, err := http.NewRequestWithContext(ctx, http.MethodGet, casLoginURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("building CAS login request: %w", err)
	}
	resp, err := m.client.Do(getReq)
	if err != nil {
		return fmt.Errorf("fetching CAS login page: %w", err)
	}
	defer resp.Body.Close()

	doc, err := html.Parse(resp.Body)
	if err != nil {
		return fmt.Errorf("parsing CAS login page: %w", err)
	}

	lt := inputValue(doc, "lt")
	execution := inputValue(doc, "execution")
	// CAS 6.x removed the lt (Login Ticket) field; only execution is required.
	if execution == "" {
		return fmt.Errorf("could not extract CAS execution token from login page")
	}

	// Step 2: POST credentials along with the CAS tokens.
	form := url.Values{
		"username":  {email},
		"password":  {password},
		"execution": {execution},
		"_eventId":  {"submit"},
		"submit":    {""},
	}
	if lt != "" {
		form.Set("lt", lt)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, casLoginURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://login.manning.com")
	req.Header.Set("User-Agent", userAgent)

	loginResp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("submitting CAS login: %w", err)
	}
	defer loginResp.Body.Close()

	// A successful CAS login redirects off the login host. If we end up back
	// on the CAS login host, the credentials were rejected. We derive the
	// expected login host from casLoginURL so tests can swap both atomically.
	loginHost, _ := casLoginHost()
	if loginHost != "" && strings.Contains(loginResp.Request.URL.Host, loginHost) {
		return fmt.Errorf("login failed — check your Manning credentials")
	}
	return nil
}

func casLoginHost() (string, error) {
	u, err := url.Parse(casLoginURL)
	if err != nil {
		return "", err
	}
	return u.Host, nil
}

// parseBooks walks the dashboard HTML and extracts books from #productTable.
func parseBooks(body io.Reader) ([]platform.Book, error) {
	doc, err := html.Parse(body)
	if err != nil {
		return nil, fmt.Errorf("parsing dashboard HTML: %w", err)
	}

	var books []platform.Book
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "tr" && hasClass(n, "license-row") {
			if book, ok := extractBook(n); ok {
				books = append(books, book)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return books, nil
}

func extractBook(row *html.Node) (platform.Book, bool) {
	if findFirst(row, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "meap-cancelled")
	}) != nil {
		return platform.Book{}, false
	}

	title := innerText(findFirst(row, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "product-title")
	}))

	// Extract productId from the download link: ?productId=123&downloadFormat=...
	productID := ""
	var walkLinks func(*html.Node)
	walkLinks = func(n *html.Node) {
		if productID != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key == "href" && strings.Contains(a.Val, "productId=") {
					u, err := url.Parse(a.Val)
					if err == nil {
						productID = u.Query().Get("productId")
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walkLinks(c)
		}
	}
	walkLinks(row)

	if title == "" || productID == "" {
		return platform.Book{}, false
	}

	// MEAP books carry a "last update: YYYY-MM-DD" line that changes with each
	// Edition; finished books have no such div, leaving the signal empty so
	// Sync keeps its "skip if file exists" behaviour for them. The dashboard
	// layout grimoire scrapes (productId/downloadFormat links) and this
	// meap-last-updated div coexist in the same row. See ADR-0002.
	editionSignal := strings.TrimSpace(strings.TrimPrefix(
		strings.TrimSpace(innerText(findFirst(row, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "meap-last-updated")
		}))),
		"last update:"))

	// Detect available formats from download links in the row.
	var formats []string
	seen := map[string]bool{}
	var walkFormats func(*html.Node)
	walkFormats = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key == "href" && strings.Contains(a.Val, "downloadFormat=") {
					u, _ := url.Parse(a.Val)
					f := strings.ToLower(u.Query().Get("downloadFormat"))
					if f == "kindle" {
						f = "mobi"
					}
					if f != "" && !seen[f] {
						seen[f] = true
						formats = append(formats, f)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walkFormats(c)
		}
	}
	walkFormats(row)

	return platform.Book{
		Title:         strings.TrimSpace(title),
		Formats:       formats,
		Platform:      "manning",
		ID:            productID,
		EditionSignal: editionSignal,
	}, true
}

// inputValue finds a hidden <input name="name"> and returns its value attribute.
func inputValue(n *html.Node, name string) string {
	var result string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if result != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "input" {
			var inputName, inputVal string
			for _, a := range n.Attr {
				switch a.Key {
				case "name":
					inputName = a.Val
				case "value":
					inputVal = a.Val
				}
			}
			if inputName == name {
				result = inputVal
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return result
}

func hasClass(n *html.Node, class string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, c := range strings.Fields(a.Val) {
				if c == class {
					return true
				}
			}
		}
	}
	return false
}

func findFirst(n *html.Node, match func(*html.Node) bool) *html.Node {
	if match(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findFirst(c, match); found != nil {
			return found
		}
	}
	return nil
}

func innerText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
