package humblebundle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"

	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/platform"
)

// URLs are vars (not consts) so tests can repoint them at an httptest server.
// Production code never mutates them.
var (
	orderAPIURL = "https://www.humblebundle.com/api/v1/order/%s?all_tpkds=true"
	hbHost      = "https://www.humblebundle.com"
)

type HumbleBundle struct {
	client    *http.Client
	orderKeys []string
}

func New(orderKeys []string, sessionCookie string) (*HumbleBundle, error) {
	if sessionCookie == "" {
		return nil, fmt.Errorf("session_cookie is empty — log into humblebundle.com in your browser, copy the value of the `_simpleauth_sess` cookie (DevTools → Application → Cookies), and set it under [humble_bundle] session_cookie in ~/.config/grimoire/credentials.toml")
	}

	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(hbHost)
	jar.SetCookies(u, []*http.Cookie{{Name: "_simpleauth_sess", Value: sessionCookie}})
	return &HumbleBundle{
		client:    &http.Client{Jar: jar},
		orderKeys: orderKeys,
	}, nil
}

func (h *HumbleBundle) Name() string { return "humble-bundle" }

func (h *HumbleBundle) Books(ctx context.Context) ([]platform.Book, error) {
	var all []platform.Book
	for _, key := range h.orderKeys {
		books, err := h.booksForOrder(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("order key %q: %w", key, err)
		}
		all = append(all, books...)
	}
	return all, nil
}

func (h *HumbleBundle) Download(ctx context.Context, book platform.Book, format, destPath string) error {
	// book.ID encodes "orderKey:machineName" so we can fetch the right order.
	parts := strings.SplitN(book.ID, ":", 2)
	if len(parts) != 2 {
		return fmt.Errorf("invalid book ID: %q", book.ID)
	}
	orderKey, machineName := parts[0], parts[1]

	order, err := h.fetchOrder(ctx, orderKey)
	if err != nil {
		return err
	}

	for _, sub := range order.Subproducts {
		if sub.MachineName != machineName {
			continue
		}
		for _, dl := range sub.Downloads {
			if dl.Platform != "ebook" {
				continue
			}
			for _, ds := range dl.DownloadStruct {
				if strings.EqualFold(ds.Name, format) {
					return download.File(ctx, ds.URL.Web, destPath, h.client)
				}
			}
		}
	}
	return fmt.Errorf("no %s download found for %q", format, book.Title)
}

func (h *HumbleBundle) booksForOrder(ctx context.Context, key string) ([]platform.Book, error) {
	order, err := h.fetchOrder(ctx, key)
	if err != nil {
		return nil, err
	}
	return parseOrder(key, order), nil
}

// parseOrder turns a decoded Humble order into the canonical Book list,
// keeping only ebook subproducts. Extracted so it can be unit-tested without
// hitting the API.
func parseOrder(key string, order *humbleOrder) []platform.Book {
	var books []platform.Book
	for _, sub := range order.Subproducts {
		var formats []string
		seen := map[string]bool{}
		for _, dl := range sub.Downloads {
			if dl.Platform != "ebook" {
				continue
			}
			for _, ds := range dl.DownloadStruct {
				f := strings.ToLower(ds.Name)
				// Normalize "pdf (hd)" → "pdf"
				if strings.HasPrefix(f, "pdf") {
					f = "pdf"
				}
				if f != "" && !seen[f] {
					seen[f] = true
					formats = append(formats, f)
				}
			}
		}
		if len(formats) == 0 {
			continue // not an ebook product
		}
		books = append(books, platform.Book{
			Title:    sub.HumanName,
			Formats:  formats,
			Platform: "humble-bundle",
			ID:       key + ":" + sub.MachineName,
		})
	}
	return books
}

func (h *HumbleBundle) fetchOrder(ctx context.Context, key string) (*humbleOrder, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(orderAPIURL, key), http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching order: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("order API returned 401 — your session_cookie is expired or invalid; log into humblebundle.com again and update [humble_bundle] session_cookie in credentials.toml")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("order API returned status %d", resp.StatusCode)
	}

	var order humbleOrder
	if err := json.NewDecoder(resp.Body).Decode(&order); err != nil {
		return nil, fmt.Errorf("decoding order: %w", err)
	}
	return &order, nil
}

type humbleOrder struct {
	GameKey     string             `json:"gamekey"`
	Subproducts []humbleSubproduct `json:"subproducts"`
}

type humbleSubproduct struct {
	MachineName string           `json:"machine_name"`
	HumanName   string           `json:"human_name"`
	Downloads   []humbleDownload `json:"downloads"`
}

type humbleDownload struct {
	MachineName    string             `json:"machine_name"`
	Platform       string             `json:"platform"`
	DownloadStruct []humbleDownloadDS `json:"download_struct"`
}

type humbleDownloadDS struct {
	Name      string         `json:"name"`
	HumanSize string         `json:"human_size"`
	URL       humbleURLBlock `json:"url"`
}

type humbleURLBlock struct {
	Web string `json:"web"`
}
