package platform

import "context"

type Book struct {
	Title    string
	Authors  []string
	Formats  []string // available formats: "epub", "pdf", "mobi"
	Platform string
	ID       string            // platform-specific identifier (e.g. Manning productId)
	URLs     map[string]string // format → direct download URL, populated when known at discovery time
}

type Platform interface {
	Name() string
	Books(ctx context.Context) ([]Book, error)
	Download(ctx context.Context, book Book, format, destPath string) error
}
