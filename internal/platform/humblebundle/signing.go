package humblebundle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Download links on the rebuilt site are signed CDN URLs that expire after
// about a day. The purchase page only lists relative file paths; the signed
// URL comes from, in order of cost:
//
//  1. the purchase page itself (some purchases embed `signedUrls`);
//  2. the product page /home/library/content/<productID>;
//  3. the `getSignedUrlsForEntitlements` Next.js server action, called the
//     way the site's download button calls it.
//
// The action is addressed by a hash that changes on every Humble deploy, so
// it is looked up by name in the page's JavaScript chunks once per run.
// Strategy after smbl64/humble-cli (MIT), reimplemented here. See ADR-0006.

const signedURLsActionName = "getSignedUrlsForEntitlements"

var (
	actionIDPattern = regexp.MustCompile(`createServerReference\)\("([0-9a-f]{40,64})"[^)]{0,200}"` + signedURLsActionName + `"`)
	chunkPattern    = regexp.MustCompile(`/_next/static/chunks/[^"'\\\s]+?\.js`)
)

// actionCache remembers the action ID for the run, including a failed
// lookup, so a library of hundreds of books scans the chunks only once.
type actionCache struct {
	id    string
	tried bool
}

// signedURL returns the signed URL of one file of product p, caching every
// signed URL learned along the way under bookID.
func (h *HumbleBundle) signedURL(ctx context.Context, bookID string, p *product, path string) (string, error) {
	if u := h.signed[bookID][path]; u != "" {
		return u, nil
	}
	sources := []func(context.Context, *product) (map[string]string, error){
		func(context.Context, *product) (map[string]string, error) { return p.signed, nil },
		h.signedFromProductPage,
		h.signedFromAction,
	}
	for _, source := range sources {
		urls, err := source(ctx, p)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			continue // the next source may still work
		}
		if u := urls[path]; u != "" {
			h.signed[bookID] = urls
			return u, nil
		}
	}
	return "", fmt.Errorf("could not get a signed download link for %q — the session may have expired (run `grimoire doctor`) or Humble's site changed", p.title)
}

func (h *HumbleBundle) signedFromProductPage(ctx context.Context, p *product) (map[string]string, error) {
	html, err := h.get(ctx, h.host+libraryPath+"/content/"+url.PathEscape(p.id), false)
	if err != nil {
		return nil, err
	}
	return signedURLsIn(parseFlight(extractNextPayload(html)), p.id), nil
}

func (h *HumbleBundle) signedFromAction(ctx context.Context, p *product) (map[string]string, error) {
	id, err := h.actionID(ctx, p.bundleID)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal([][]string{{p.id}})
	if err != nil {
		return nil, err
	}
	tree, err := routerStateTree(p.bundleID)
	if err != nil {
		return nil, err
	}
	pageURL := h.purchaseURL(p.bundleID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pageURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	h.setHeaders(req)
	req.Header.Set("Next-Action", id)
	req.Header.Set("Next-Router-State-Tree", tree)
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	req.Header.Set("Accept", "text/x-component")
	req.Header.Set("Origin", h.host)
	req.Header.Set("Referer", pageURL)
	payload, err := h.do(req)
	if err != nil {
		return nil, err
	}
	return signedURLsIn(parseFlight(payload), p.id), nil
}

// actionID finds the server action hash in the purchase page's chunks.
func (h *HumbleBundle) actionID(ctx context.Context, bundleID string) (string, error) {
	if h.action.tried {
		if h.action.id == "" {
			return "", fmt.Errorf("server action %s not found", signedURLsActionName)
		}
		return h.action.id, nil
	}
	html, err := h.get(ctx, h.purchaseURL(bundleID), false)
	if err != nil {
		return "", err
	}
	h.action.tried = true
	seen := map[string]bool{}
	for _, chunk := range chunkPattern.FindAllString(html, -1) {
		if seen[chunk] {
			continue
		}
		seen[chunk] = true
		js, err := h.get(ctx, h.host+chunk, false)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			continue
		}
		if m := actionIDPattern.FindStringSubmatch(js); m != nil {
			h.action.id = m[1]
			return m[1], nil
		}
	}
	return "", fmt.Errorf("server action %s not found", signedURLsActionName)
}

// routerStateTree builds the Next-Router-State-Tree header Next.js expects on
// a server action POSTed to /home/library/<id>: the route segments of that
// page, URL-encoded JSON.
func routerStateTree(bundleID string) (string, error) {
	page := []any{"__PAGE__", map[string]any{}, nil, nil, 0}
	segment := []any{[]any{"id", bundleID, "d", nil}, map[string]any{"children": page}, nil, nil, 0}
	library := []any{"library", map[string]any{"children": []any{segment, nil, nil, 4}}, nil, nil, 8}
	home := []any{"home", map[string]any{"children": library}, nil, nil, 8}
	account := []any{"(account)", map[string]any{"children": home}, nil, nil, 8}
	root := []any{[]any{"", map[string]any{"children": []any{"(default)", map[string]any{"children": account}, nil, nil, 24}}}}
	b, err := json.Marshal(root)
	if err != nil {
		return "", err
	}
	return url.QueryEscape(string(b)), nil
}

// signedURLsIn finds the signed URLs of productID in decoded flight values.
// Humble wraps them as
//
//	{"subproductMachineName": "<product>",
//	 "signedUrls": {"<product>": {"<download key>": {"<file path>": "<url>"}}}}
//
// and the result is flattened to file path → signed URL.
func signedURLsIn(values []any, productID string) map[string]string {
	wrappers := findMaps(values, "subproductMachineName")
	for _, w := range wrappers {
		if asString(w["subproductMachineName"]) == productID {
			if urls := flattenSigned(w, productID); len(urls) > 0 {
				return urls
			}
		}
	}
	// A response about a single product is unambiguous even if its machine
	// name differs from the entitlement ID.
	if len(wrappers) == 1 {
		return signedURLsFor(wrappers[0], productID)
	}
	return nil
}

// signedURLsFor unwraps the signedUrls field of a purchase-page entitlement.
func signedURLsFor(v any, productID string) map[string]string {
	w := asMap(v)
	if w == nil {
		return nil
	}
	if sub := asString(w["subproductMachineName"]); sub != "" {
		productID = sub
	}
	return flattenSigned(w, productID)
}

func flattenSigned(wrapper map[string]any, productID string) map[string]string {
	out := map[string]string{}
	for _, byPath := range asMap(asMap(wrapper["signedUrls"])[productID]) {
		for path, u := range asMap(byPath) {
			if s := asString(u); s != "" {
				out[path] = s
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
