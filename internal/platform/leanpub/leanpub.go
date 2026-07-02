// Package leanpub implements the Leanpub Platform.
//
// Auth uses a manually-copied browser cookie ("name=value; name2=value2; …")
// rather than scripted login, because the Leanpub sign-in form is
// reCAPTCHA-protected and the Leanpub API only exposes author-side endpoints.
// See CONTEXT.md → Leanpub Cookie and ROADMAP.md item 5.
package leanpub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/platform"
	"github.com/carloslimasis/grimoire/internal/ui"
)

// URLs are vars (not consts) so tests can repoint them at an httptest server.
var (
	libraryURL  = "https://leanpub.com/library"
	bookURLTmpl = "https://leanpub.com/library/books/%s"
	host        = "https://leanpub.com"
)

// downloadLinkRe extracts the per-format signed download URL embedded in the
// per-book detail page. Leanpub serves these from /s/<TOKEN>.<format> for
// authenticated users. The token is unique per purchase and changes when the
// book is republished. Two token shapes have been observed in the wild: a
// 32-char uppercase hex string for older purchases and a base64url-style
// string (mixed case, digits, `-`, `_`) for newer ones — the character class
// here covers both.
var downloadLinkRe = regexp.MustCompile(`/s/([A-Za-z0-9_-]+)\.(pdf|epub|mobi)`)

// errSessionExpired is returned through the HTTP redirect path when Leanpub
// bounces an unauthenticated request to /sign_in.
var errSessionExpired = errors.New("leanpub redirected to /sign_in — your cookie is expired, refresh it (see README → Leanpub)")

type Leanpub struct {
	client *http.Client
}

func New(cookieHeader string) (*Leanpub, error) {
	if cookieHeader == "" {
		return nil, fmt.Errorf("leanpub cookie is empty — log in to leanpub.com in your browser, copy the cookies from DevTools → Application → Cookies → leanpub.com, and set them under [leanpub] cookie in ~/.config/grimoire/credentials.toml")
	}
	cookies := parseCookieHeader(cookieHeader)
	if len(cookies) == 0 {
		// Intentionally do NOT echo cookieHeader — it is a session secret.
		return nil, errors.New("leanpub cookie contains no name=value pairs — expected format is \"name=value; name2=value2; …\" (copy from DevTools → Network → request to /library → header `cookie:`)")
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("cookie jar: %w", err)
	}
	u, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("parsing host: %w", err)
	}
	jar.SetCookies(u, cookies)

	client := &http.Client{
		Jar: jar,
		// Detect cookie expiry: an unauthenticated /library bounces to /sign_in.
		// We surface that as a typed error instead of silently following.
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if strings.Contains(req.URL.Path, "/sign_in") {
				return errSessionExpired
			}
			return nil
		},
	}
	return &Leanpub{client: client}, nil
}

func (l *Leanpub) Name() string { return "leanpub" }

func (l *Leanpub) Books(ctx context.Context) ([]platform.Book, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, libraryURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := l.client.Do(req)
	if err != nil {
		// CheckRedirect wraps errSessionExpired into a url.Error; unwrap it.
		if errors.Is(err, errSessionExpired) {
			return nil, errSessionExpired
		}
		return nil, fmt.Errorf("fetching library: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("library returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading library: %w", err)
	}

	if ui.Verbose {
		dumpFile := filepath.Join(os.TempDir(), "leanpub-library.html")
		// 0600: authenticated library content in a shared temp dir (matches the
		// per-book detail dump below, which already used 0600).
		if writeErr := os.WriteFile(dumpFile, body, 0o600); writeErr == nil {
			ui.Step(fmt.Sprintf("library HTML dumped to %s", dumpFile))
		}
	}

	return parseLibrary(body)
}

func (l *Leanpub) Download(ctx context.Context, book platform.Book, format, destPath string) error {
	// The /library loader data exposes which formats exist but not the signed
	// download URL — that lives on the per-book detail page as /s/<HEX>.<fmt>.
	// We fetch the detail page, scrape the link for the requested format, then
	// download from there. CheckRedirect already turns a session-expired
	// bounce into errSessionExpired for us.
	detailURL := fmt.Sprintf(bookURLTmpl, book.ID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, detailURL, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := l.client.Do(req)
	if err != nil {
		if errors.Is(err, errSessionExpired) {
			return errSessionExpired
		}
		return fmt.Errorf("fetching book detail for %q: %w", book.Title, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("book detail for %q returned status %d", book.Title, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading book detail for %q: %w", book.Title, err)
	}

	downloadPath, found := findDownloadPath(body, format)
	if !found {
		if ui.Verbose {
			dumpFile := filepath.Join(os.TempDir(), fmt.Sprintf("leanpub-book-%s.html", sanitizeForFilename(book.ID)))
			if writeErr := os.WriteFile(dumpFile, body, 0o600); writeErr == nil {
				ui.Step(fmt.Sprintf("book detail HTML dumped to %s", dumpFile))
			}
		}
		return fmt.Errorf("no /s/<token>.%s link in detail page for %q — Leanpub may have changed its page format; re-run with --verbose to dump the page", format, book.Title)
	}
	return download.File(ctx, host+downloadPath, destPath, l.client)
}

// findDownloadPath returns the first `/s/<HEX>.<format>` path in the page that
// matches the requested format (case-insensitive). The path is host-relative
// because Leanpub embeds it as `/s/...` — the caller prepends `host`.
func findDownloadPath(body []byte, format string) (string, bool) {
	for _, m := range downloadLinkRe.FindAllSubmatch(body, -1) {
		if strings.EqualFold(string(m[2]), format) {
			return string(m[0]), true
		}
	}
	return "", false
}

// sanitizeForFilename keeps the verbose dump filenames filesystem-safe and,
// crucially, distinguishable across books: Leanpub book IDs share a long
// `gid://leanpub/Reader::PurchasedPackage/` prefix, so we read from the END
// of the string where the per-purchase token lives.
func sanitizeForFilename(s string) string {
	const limit = 24
	keep := make([]byte, 0, limit)
	for i := len(s) - 1; i >= 0 && len(keep) < limit; i-- {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z':
			keep = append(keep, c)
		}
	}
	if len(keep) == 0 {
		return "unknown"
	}
	// keep was appended right-to-left; reverse so the dump filename matches
	// the readable suffix of the ID.
	for i, j := 0, len(keep)-1; i < j; i, j = i+1, j-1 {
		keep[i], keep[j] = keep[j], keep[i]
	}
	return string(keep)
}

// parseLibrary extracts books from the Leanpub /library HTML.
//
// Leanpub renders /library as a React Router (Remix v7) SSR page. The library
// shelves are not directly in the DOM as <a href="…">; instead the loader data
// is serialised into a single `window.__reactRouterContext.streamController.
// enqueue("…")` call as a turbo-stream-ish payload: one flat JSON array where
// values are deduplicated and referenced by index, objects use `_N` keys (N
// being the index of the field name), and the special value `-5` means
// undefined.
//
// We extract the enqueue payload, decode it, then walk:
//
//	root → loaderData → routes/library+/books/route → libraryBooks → [book…]
//
// Each book yields slug, title, authorString, pdfAvailable, epubAvailable.
// Download URLs follow Leanpub's canonical `https://leanpub.com/<slug>.<fmt>`
// pattern for authenticated users.
func parseLibrary(body []byte) ([]platform.Book, error) {
	if len(body) == 0 {
		return nil, errors.New("library page was empty")
	}

	payload := streamPayloadRe.FindSubmatch(body)
	if payload == nil {
		return nil, errors.New("could not find streamController.enqueue payload in /library HTML — Leanpub may have changed its page format; run with --verbose, then share the dumped HTML with the grimoire maintainer")
	}

	// The enqueue argument is a JS string literal; the regex captures the
	// content between the outer quotes, so we just need to undo JSON-style
	// backslash escapes to recover the underlying JSON array.
	raw, err := strconv.Unquote(`"` + string(payload[1]) + `"`)
	if err != nil {
		return nil, fmt.Errorf("unquoting stream payload: %w", err)
	}

	var nodes []any
	if err := json.Unmarshal([]byte(raw), &nodes); err != nil {
		return nil, fmt.Errorf("decoding stream payload: %w", err)
	}
	if len(nodes) == 0 {
		return nil, errors.New("stream payload was empty")
	}

	rootObj, ok := resolveNode(nodes, 0).(map[string]any)
	if !ok {
		return nil, errors.New("stream payload root is not an object")
	}
	loader, _ := rootObj["loaderData"].(map[string]any)
	libraryRoute, _ := loader["routes/library+/books/route"].(map[string]any)
	booksAny, _ := libraryRoute["libraryBooks"].([]any)
	if len(booksAny) == 0 {
		return nil, errors.New("loaderData did not contain libraryBooks — your account may have no books, or Leanpub changed the route shape")
	}

	out := make([]platform.Book, 0, len(booksAny))
	for _, b := range booksAny {
		bookObj, ok := b.(map[string]any)
		if !ok {
			continue
		}
		id, _ := bookObj["id"].(string)
		title, _ := bookObj["title"].(string)
		if id == "" || title == "" {
			continue
		}
		author, _ := bookObj["authorString"].(string)

		var formats []string
		if v, _ := bookObj["pdfAvailable"].(bool); v {
			formats = append(formats, "pdf")
		}
		if v, _ := bookObj["epubAvailable"].(bool); v {
			formats = append(formats, "epub")
		}
		if len(formats) == 0 {
			continue
		}

		// URLs is left nil: the per-format signed /s/<TOKEN>.<fmt> URL is not
		// in the library loader data, it lives on the per-book detail page
		// and is fetched lazily in Download.
		book := platform.Book{
			Title:    title,
			Platform: "leanpub",
			ID:       id,
			Formats:  formats,
		}
		if author != "" {
			book.Authors = []string{author}
		}
		out = append(out, book)
	}
	if len(out) == 0 {
		return nil, errors.New("parsed library payload but no purchased books had downloadable formats")
	}
	return out, nil
}

// streamPayloadRe captures the single argument of the SSR
// streamController.enqueue("…") call that carries the loader data.
var streamPayloadRe = regexp.MustCompile(`streamController\.enqueue\("((?:\\.|[^"\\])*)"\)`)

// resolveNode returns the value at idx in the React-Router-style stream,
// recursively resolving _N field references and array index refs into
// plain Go values. `-5` (and any negative index) maps to nil.
func resolveNode(nodes []any, idx int) any {
	if idx < 0 || idx >= len(nodes) {
		return nil
	}
	return resolveValue(nodes, nodes[idx])
}

func resolveValue(nodes []any, v any) any {
	switch n := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(n))
		for k, val := range n {
			if !strings.HasPrefix(k, "_") {
				out[k] = resolveValue(nodes, val)
				continue
			}
			fieldIdx, err := strconv.Atoi(k[1:])
			if err != nil {
				continue
			}
			fieldName, _ := resolveNode(nodes, fieldIdx).(string)
			if fieldName == "" {
				continue
			}
			valIdx, ok := val.(float64)
			if !ok {
				out[fieldName] = resolveValue(nodes, val)
				continue
			}
			out[fieldName] = resolveNode(nodes, int(valIdx))
		}
		return out
	case []any:
		out := make([]any, 0, len(n))
		for _, item := range n {
			if idx, ok := item.(float64); ok {
				out = append(out, resolveNode(nodes, int(idx)))
			} else {
				out = append(out, resolveValue(nodes, item))
			}
		}
		return out
	default:
		return v
	}
}

// parseCookieHeader splits a header-style "name=value; name2=value2" string
// into individual http.Cookie values. Pairs without a `=` or with an empty
// name are skipped silently so a stray semicolon at the end of a paste
// doesn't break the whole header.
func parseCookieHeader(s string) []*http.Cookie {
	var out []*http.Cookie
	for pair := range strings.SplitSeq(s, ";") {
		pair = strings.TrimSpace(pair)
		eq := strings.Index(pair, "=")
		if eq < 1 {
			continue
		}
		out = append(out, &http.Cookie{
			Name:  strings.TrimSpace(pair[:eq]),
			Value: strings.TrimSpace(pair[eq+1:]),
		})
	}
	return out
}

const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
