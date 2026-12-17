package pragprog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/platform"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const (
	loginURL   = "https://transactions.sendowl.com/customer_accounts/164668/login"
	libraryURL = "https://transactions.sendowl.com/customer_accounts/164668"

	// maxConcurrentDownloadPages bounds how many SendOwl download pages are
	// fetched in parallel while scraping the library. Page-load wait (not
	// Chromium boot) dominates this loop for libraries with more than a
	// handful of orders — measured 2026-07-02: ~1.7s/page sequential vs a
	// fixed ~2.3s browser launch, so throughput scales with order count.
	maxConcurrentDownloadPages = 3
)

// Pragprog stores the fully-resolved library snapshot. All scraping happens
// during New(); the browser is closed before New() returns. This avoids
// holding a long-lived Rod browser process — having two Rod-based platforms
// alive at once (pragprog + casadocodigo) made both lose their authentication
// state.
type Pragprog struct {
	books []platform.Book
}

func New(ctx context.Context, email, password string) (*Pragprog, error) {
	launchStart := time.Now()
	l := launcher.New().Headless(true).NoSandbox(true)
	u, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launching browser: %w", err)
	}
	defer l.Kill()

	browser := rod.New().ControlURL(u)
	if err := browser.Connect(); err != nil {
		return nil, fmt.Errorf("connecting to browser: %w", err)
	}
	defer browser.MustClose()
	ui.Step(fmt.Sprintf("pragprog: browser launched in %s", time.Since(launchStart)))

	loginStart := time.Now()
	if err := loginOn(ctx, browser, email, password); err != nil {
		return nil, fmt.Errorf("pragprog login: %w", err)
	}
	ui.Step(fmt.Sprintf("pragprog: login completed in %s", time.Since(loginStart)))

	scrapeStart := time.Now()
	books, err := scrapeLibrary(ctx, browser)
	if err != nil {
		return nil, fmt.Errorf("pragprog library: %w", err)
	}
	ui.Step(fmt.Sprintf("pragprog: scraped %d books in %s", len(books), time.Since(scrapeStart)))
	return &Pragprog{books: books}, nil
}

func (p *Pragprog) Name() string { return "pragprog" }

func (p *Pragprog) Books(ctx context.Context) ([]platform.Book, error) {
	return p.books, nil
}

func (p *Pragprog) Download(ctx context.Context, book platform.Book, format, destPath string) error {
	u, ok := book.URLs[format]
	if !ok {
		return fmt.Errorf("no URL for format %q in book %q", format, book.Title)
	}
	return download.File(ctx, u, destPath, nil)
}

func scrapeLibrary(ctx context.Context, browser *rod.Browser) ([]platform.Book, error) {
	page, err := browser.Page(proto.TargetCreateTarget{URL: libraryURL})
	if err != nil {
		return nil, fmt.Errorf("opening library page: %w", err)
	}
	defer page.Close()
	if err := page.Context(ctx).WaitLoad(); err != nil {
		return nil, fmt.Errorf("waiting for library page: %w", err)
	}

	if info, err := page.Info(); err == nil && isLoginURL(info.URL) {
		return nil, fmt.Errorf("session not authenticated after login (SendOwl redirected back to its login page) — %s", loginHint)
	}

	ordersEl, err := page.Context(ctx).Element("#ordersjson")
	if err != nil {
		return nil, fmt.Errorf("finding orders element: %w", err)
	}
	dataOrders, err := ordersEl.Attribute("data-orders")
	if err != nil || dataOrders == nil || *dataOrders == "" {
		return nil, fmt.Errorf("reading orders data: %w", err)
	}

	var orders []struct {
		ID          string `json:"id"`
		Items       string `json:"items"`
		DownloadURL string `json:"download_url"`
	}
	if err := json.Unmarshal([]byte(*dataOrders), &orders); err != nil {
		return nil, fmt.Errorf("parsing orders JSON: %w", err)
	}

	found := make([]*platform.Book, len(orders))
	sem := make(chan struct{}, maxConcurrentDownloadPages)
	var wg sync.WaitGroup
	fetchStart := time.Now()
	for i, o := range orders {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			formats, urls, err := formatsFromDownloadPage(ctx, browser, o.DownloadURL)
			if err != nil || len(formats) == 0 {
				return
			}
			found[i] = &platform.Book{
				Title:    o.Items,
				Platform: "pragprog",
				ID:       o.ID,
				Formats:  formats,
				URLs:     urls,
			}
		}()
	}
	wg.Wait()
	if len(orders) > 0 {
		elapsed := time.Since(fetchStart)
		ui.Step(fmt.Sprintf("pragprog: fetched %d download pages in %s (avg %s/page, %d concurrent)",
			len(orders), elapsed, elapsed/time.Duration(len(orders)), maxConcurrentDownloadPages))
	}

	books := make([]platform.Book, 0, len(orders))
	for _, b := range found {
		if b != nil {
			books = append(books, *b)
		}
	}
	return books, nil
}

// formatsFromDownloadPage navigates to a SendOwl order download page and extracts
// the available formats and their direct download URLs.
//
// The download page renders format links with text "epub: Title", "pdf: Title", etc.
// Each link URL redirects to a signed CloudFront URL that does not require auth.
func formatsFromDownloadPage(ctx context.Context, browser *rod.Browser, downloadURL string) (formats []string, urls map[string]string, err error) {
	page, err := browser.Page(proto.TargetCreateTarget{URL: downloadURL})
	if err != nil {
		return nil, nil, fmt.Errorf("opening download page: %w", err)
	}
	defer page.Close()
	if err := page.Context(ctx).WaitLoad(); err != nil {
		return nil, nil, fmt.Errorf("waiting for download page: %w", err)
	}

	links, err := page.Context(ctx).Elements(`a[href*="/file?product_id="]`)
	if err != nil {
		return nil, nil, fmt.Errorf("finding format links: %w", err)
	}

	urls = make(map[string]string)
	for _, link := range links {
		text, _ := link.Text()
		text = strings.TrimSpace(text)
		idx := strings.Index(text, ":")
		if idx < 0 {
			continue
		}
		f := strings.ToLower(strings.TrimSpace(text[:idx]))
		if f != "epub" && f != "pdf" && f != "mobi" {
			continue
		}
		href, _ := link.Attribute("href")
		if href == nil {
			continue
		}
		if _, exists := urls[f]; !exists {
			formats = append(formats, f)
			urls[f] = *href
		}
	}
	return formats, urls, nil
}

func loginOn(ctx context.Context, browser *rod.Browser, email, password string) error {
	page, err := browser.Page(proto.TargetCreateTarget{URL: loginURL})
	if err != nil {
		return fmt.Errorf("opening login page: %w", err)
	}
	defer page.Close()
	if err := page.Context(ctx).WaitLoad(); err != nil {
		return fmt.Errorf("waiting for login page: %w", err)
	}

	emailEl, err := page.Context(ctx).Element(`input[name="customer_session[email]"]`)
	if err != nil {
		return fmt.Errorf("finding email field: %w", err)
	}
	if err := emailEl.Input(email); err != nil {
		return fmt.Errorf("filling email: %w", err)
	}

	passEl, err := page.Context(ctx).Element(`input[name="customer_session[password]"]`)
	if err != nil {
		return fmt.Errorf("finding password field: %w", err)
	}
	if err := passEl.Input(password); err != nil {
		return fmt.Errorf("filling password: %w", err)
	}

	submitEl, err := page.Context(ctx).Element(`input[type="submit"]`)
	if err != nil {
		return fmt.Errorf("finding submit button: %w", err)
	}

	// WaitNavigation must be set up before the action that triggers it.
	waitNav := page.Context(ctx).WaitNavigation(proto.PageLifecycleEventNameNetworkIdle)
	if err := submitEl.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("clicking submit: %w", err)
	}
	waitNav()
	if err := ctx.Err(); err != nil {
		return err
	}

	// Submitting the form doesn't mean the login worked: SendOwl re-renders
	// its login page on bad credentials, CAPTCHAs, or rate-limiting after
	// repeated logins. Check where we landed so the failure is reported here,
	// with the site's own message, instead of surfacing later as a confusing
	// "not authenticated" from the library page.
	info, err := page.Info()
	if err != nil {
		return fmt.Errorf("reading page after login: %w", err)
	}
	return checkLoginResult(info.URL, visibleAlerts(page))
}

// loginHint is the shared remediation advice for every Pragprog
// authentication failure.
var loginHint = "verify the credentials with `grimoire config set-credentials`, and sign in at " +
	loginURL + " in your browser to rule out a CAPTCHA or a temporary block after repeated logins"

func isLoginURL(u string) bool {
	return strings.Contains(u, "/login")
}

// checkLoginResult decides whether a submitted login succeeded from the URL
// the browser landed on and the text of any alert boxes on that page.
func checkLoginResult(landedURL string, alerts []string) error {
	if !isLoginURL(landedURL) {
		return nil
	}
	if len(alerts) > 0 {
		return fmt.Errorf("SendOwl rejected the login: %q — %s", strings.Join(alerts, " / "), loginHint)
	}
	return fmt.Errorf("SendOwl rejected the login (still on the login page, no error message shown) — %s", loginHint)
}

// visibleAlerts returns the trimmed text of the page's Bootstrap alert boxes,
// best-effort: it never waits for them and ignores lookup errors, since an
// alert is only extra context for an already-detected failure. The
// <noscript> "turn on Javascript" alert is never rendered by a JS-enabled
// browser, so it produces no text here.
func visibleAlerts(page *rod.Page) []string {
	els, err := page.Elements(".alert")
	if err != nil {
		return nil
	}
	var out []string
	for _, el := range els {
		visible, err := el.Visible()
		if err != nil || !visible {
			continue
		}
		text, err := el.Text()
		if err != nil {
			continue
		}
		if t := strings.Join(strings.Fields(text), " "); t != "" {
			out = append(out, t)
		}
	}
	return out
}
