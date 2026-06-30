package platform

import "context"

type Book struct {
	Title    string
	Authors  []string
	Formats  []string // available formats: "epub", "pdf", "mobi"
	Platform string
	ID       string            // platform-specific identifier (e.g. Manning productId)
	URLs     map[string]string // format → direct download URL, populated when known at discovery time

	// EditionSignal is an opaque, per-Platform marker of which Edition this
	// record represents (Manning: the licenses "lastUpdated" timestamp). It is
	// compared for equality only, never interpreted. Empty when the Platform
	// exposes no Edition signal — Sync then keeps its "skip if file exists"
	// behaviour for that book. See ADR-0002.
	EditionSignal string
}

type Platform interface {
	Name() string
	Books(ctx context.Context) ([]Book, error)
	Download(ctx context.Context, book Book, format, destPath string) error
}
