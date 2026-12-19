// Package humblebundle reads a Humble Bundle library over plain HTTP.
//
// Humble rebuilt its site on Next.js in November 2026 and removed the JSON
// API (/api/v1/order/<key>) grimoire used before. The library now lives in
// React Server Components payloads embedded in the /home/library pages, and
// download links are signed on demand. This package reads those pages with
// the Ory session cookie the user copies from their browser. It depends on
// internals of Humble's site, not on a public API: when Humble redesigns
// again, expect it to break with a "site changed" error. See ADR-0007.
package humblebundle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/platform"
)

// hbHost is a var (not a const) so tests can repoint it at an httptest
// server. Production code never mutates it.
var hbHost = "https://www.humblebundle.com"

// pageDelay spaces out the per-purchase page fetches in Books so a large
// library doesn't hammer the site. A var so tests can zero it.
var pageDelay = 200 * time.Millisecond

const (
	libraryPath = "/home/library"
	// Humble's edge rejects obvious bots; a regular desktop Chrome UA is what
	// the browser the cookie came from sends anyway.
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
)

// errSessionExpired is returned when Humble answers as if nobody is logged
// in. The site never sends a 401 for that: the library page comes back 200
// with a guest payload, or the request is redirected to the login host.
var errSessionExpired = errors.New("humble bundle session expired or invalid — log into humblebundle.com again, copy the `ory_session_…` cookie as name=value (DevTools → Application → Cookies), and save it with `grimoire config set-credentials`")

type HumbleBundle struct {
	site   *http.Client // humblebundle.com pages; the cookie is added per request
	cdn    *http.Client // signed CDN downloads; never sees the cookie
	cookie string
	host   string

	products map[string]*product          // Book.ID → product, filled by Books
	signed   map[string]map[string]string // Book.ID → file path → signed URL
	action   actionCache
}

// product is one downloadable title inside a purchase.
type product struct {
	bundleID string
	id       string
	title    string
	files    map[string]string // format ("epub", "pdf", "mobi") → relative file path
	signed   map[string]string // file path → signed URL, when the page carries them
}

// New validates the cookie's shape; it does not touch the network. The
// cookie is sent verbatim, so a single `ory_session_<suffix>=<value>` pair
// and a full `a=b; c=d` header both work.
func New(sessionCookie string) (*HumbleBundle, error) {
	cookie := strings.TrimSpace(sessionCookie)
	if cookie == "" {
		return nil, errors.New("humble bundle session_cookie is empty — log into humblebundle.com in your browser, copy the `ory_session_…` cookie as name=value (DevTools → Application → Cookies), and save it with `grimoire config set-credentials`")
	}
	if err := CheckCookieShape(cookie); err != nil {
		return nil, err
	}

	host := hbHost
	site := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if strings.HasPrefix(req.URL.Host, "auth.") || strings.Contains(req.URL.Path, "/login") {
				return errSessionExpired
			}
			return nil
		},
	}
	return &HumbleBundle{
		site:     site,
		cdn:      &http.Client{},
		cookie:   cookie,
		host:     host,
		products: map[string]*product{},
		signed:   map[string]map[string]string{},
	}, nil
}

// CheckCookieShape reports, without touching the network, whether s holds an
// `ory_session_<suffix>=<value>` pair — either alone or inside a full
// `a=b; c=d` cookie header. The usual mistakes each get their own message:
// pasting only the value (which often ends in "=" base64 padding and so
// looks like a pair), or pasting the pre-November-2026 `_simpleauth_sess`.
func CheckCookieShape(s string) error {
	hasLegacy := false
	for _, pair := range strings.Split(s, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(pair), "=")
		name = strings.TrimSpace(name)
		switch {
		case strings.HasPrefix(name, "ory_session_") && strings.TrimSpace(value) != "":
			return nil
		case strings.HasPrefix(name, "ory_session_"):
			return errors.New("humble bundle session_cookie has an `ory_session_…` name but no value — paste it as `ory_session_…=<value>`")
		case name == "_simpleauth_sess":
			hasLegacy = true
		}
	}
	if hasLegacy {
		return errors.New("humble bundle session_cookie is the old `_simpleauth_sess`, which stopped working with Humble's November 2026 redesign — paste the `ory_session_…` cookie as `ory_session_…=<value>`")
	}
	return errors.New("humble bundle session_cookie is missing the cookie name — in DevTools → Application → Cookies copy both the Name (`ory_session_…`) and the Value, and paste them as `ory_session_…=<value>`")
}

func (h *HumbleBundle) Name() string { return "humble-bundle" }

// Books lists every purchase on /home/library, then opens each purchase page
// and keeps its DRM-free ebook products.
func (h *HumbleBundle) Books(ctx context.Context) ([]platform.Book, error) {
	payload, err := h.get(ctx, h.host+libraryPath, true)
	if err != nil {
		return nil, fmt.Errorf("library: %w", err)
	}
	ids, err := purchaseIDs(payload)
	if err != nil {
		return nil, err
	}

	var books []platform.Book
	unreadable := 0
	for i, id := range ids {
		if i > 0 {
			if err := sleep(ctx, pageDelay); err != nil {
				return nil, err
			}
		}
		products, err := h.loadPurchase(ctx, id)
		if err != nil && (errors.Is(err, errSessionExpired) || ctx.Err() != nil) {
			return nil, err
		}
		if err != nil {
			// One odd purchase (a subscription month, a gift) must not hide
			// the rest of the library.
			unreadable++
			continue
		}
		for _, p := range products {
			books = append(books, p.book())
		}
	}
	if unreadable > 0 && unreadable == len(ids) {
		return nil, fmt.Errorf("none of the %d purchase pages could be read — Humble's site may have changed", len(ids))
	}
	return books, nil
}

func (h *HumbleBundle) Download(ctx context.Context, book platform.Book, format, destPath string) error {
	bundleID, _, ok := strings.Cut(book.ID, ":")
	if !ok || bundleID == "" {
		return fmt.Errorf("invalid book ID: %q", book.ID)
	}
	p := h.products[book.ID]
	if p == nil {
		// Download without a prior Books in this process: read the purchase.
		if _, err := h.loadPurchase(ctx, bundleID); err != nil {
			return err
		}
		if p = h.products[book.ID]; p == nil {
			return fmt.Errorf("%q is no longer in purchase %s", book.Title, bundleID)
		}
	}

	path, ok := p.files[strings.ToLower(format)]
	if !ok {
		return fmt.Errorf("no %s download found for %q", format, book.Title)
	}
	signedURL, err := h.signedURL(ctx, book.ID, p, path)
	if err != nil {
		return err
	}
	if err := download.File(ctx, signedURL, destPath, h.cdn); err != nil {
		// Signed links expire; drop the cache so a retry signs again.
		delete(h.signed, book.ID)
		return err
	}
	return nil
}

// loadPurchase reads one purchase page and records its ebook products.
func (h *HumbleBundle) loadPurchase(ctx context.Context, bundleID string) ([]*product, error) {
	html, err := h.get(ctx, h.purchaseURL(bundleID), false)
	if err != nil {
		return nil, fmt.Errorf("purchase %s: %w", bundleID, err)
	}
	item := findMap(parseFlight(extractNextPayload(html)), "userLibraryItem")
	if item == nil {
		return nil, fmt.Errorf("purchase %s: page has no userLibraryItem — Humble's site may have changed", bundleID)
	}
	products := parsePurchase(bundleID, asMap(item["userLibraryItem"]))
	for _, p := range products {
		h.products[p.bookID()] = p
	}
	return products, nil
}

func (h *HumbleBundle) purchaseURL(bundleID string) string {
	return h.host + libraryPath + "/" + bundleID
}

// get fetches a humblebundle.com page with the session cookie. rsc asks
// Next.js for the bare flight payload instead of HTML.
func (h *HumbleBundle) get(ctx context.Context, rawURL string, rsc bool) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return "", err
	}
	h.setHeaders(req)
	if rsc {
		req.Header.Set("RSC", "1")
		req.Header.Set("Accept", "text/x-component")
	} else {
		req.Header.Set("Accept", "text/html")
	}
	return h.do(req)
}

func (h *HumbleBundle) setHeaders(req *http.Request) {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Cookie", h.cookie)
}

func (h *HumbleBundle) do(req *http.Request) (string, error) {
	resp, err := h.site.Do(req)
	if err != nil {
		if errors.Is(err, errSessionExpired) {
			return "", errSessionExpired
		}
		return "", err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", errSessionExpired
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("unexpected status %d from %s", resp.StatusCode, req.URL.Path)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", req.URL.Path, err)
	}
	return string(body), nil
}

// purchaseIDs extracts the purchase IDs from the /home/library flight
// payload. A payload without bundleItems is what a guest sees, so it reads
// as an expired session.
func purchaseIDs(payload string) ([]string, error) {
	container := findMap(parseFlight(payload), "bundleItems")
	if container == nil {
		return nil, errSessionExpired
	}
	var ids []string
	for _, raw := range asSlice(container["bundleItems"]) {
		if id := asString(asMap(raw)["id"]); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// parsePurchase turns a purchase page's userLibraryItem into its ebook
// products: DRM-free entitlements with at least one file whose platform is
// "ebook". Games, audio and video are skipped.
func parsePurchase(bundleID string, item map[string]any) []*product {
	var out []*product
	for _, raw := range asSlice(asMap(item["entitlements"])["downloads"]) {
		ent := asMap(raw)
		if asString(ent["type"]) != "download_drm_free" {
			continue
		}
		p := &product{
			bundleID: bundleID,
			id:       asString(ent["id"]),
			title:    asString(ent["title"]),
			files:    map[string]string{},
			signed:   signedURLsFor(ent["signedUrls"], asString(ent["id"])),
		}
		exact := map[string]bool{}
		for _, dl := range asSlice(ent["downloads"]) {
			dlm := asMap(dl)
			// Measured on a live library (2026-12-19): `platform` is "ebook"
			// and `key` is the product's machine name. `key == "ebook"` is
			// kept as a fallback for the shape humble-cli's fixtures show.
			if asString(dlm["platform"]) != "ebook" && asString(dlm["key"]) != "ebook" {
				continue
			}
			for _, ds := range asSlice(dlm["downloadStruct"]) {
				dsm := asMap(ds)
				name := strings.ToLower(strings.TrimSpace(asString(dsm["name"])))
				path := asString(asMap(dsm["url"])["web"])
				format := normalizeFormat(name)
				if format == "" || path == "" {
					continue
				}
				// Prefer the plain file ("PDF") over a variant ("PDF (HD)").
				if _, seen := p.files[format]; !seen || (name == format && !exact[format]) {
					p.files[format] = path
					exact[format] = name == format
				}
			}
		}
		if p.id == "" || len(p.files) == 0 {
			continue // not an ebook, or Humble's file-less "No Content" entry
		}
		out = append(out, p)
	}
	return out
}

// normalizeFormat maps a downloadStruct name to a grimoire format, or ""
// for anything that is not an ebook file.
func normalizeFormat(name string) string {
	for _, f := range []string{"epub", "pdf", "mobi"} {
		if strings.HasPrefix(name, f) {
			return f
		}
	}
	return ""
}

func (p *product) bookID() string { return p.bundleID + ":" + p.id }

func (p *product) book() platform.Book {
	formats := make([]string, 0, len(p.files))
	for _, f := range []string{"epub", "pdf", "mobi"} {
		if _, ok := p.files[f]; ok {
			formats = append(formats, f)
		}
	}
	return platform.Book{
		Title:    p.title,
		Formats:  formats,
		Platform: "humble-bundle",
		ID:       p.bookID(),
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
