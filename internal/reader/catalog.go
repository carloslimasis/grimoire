// Package reader is the Reader's backend: an HTTP handler that serves the
// books grimoire has already downloaded (EPUB, MOBI/AZW3, PDF), their
// covers and metadata, reading progress and settings, plus the embedded UI.
// The desktop app (desktop/, ADR-0004) mounts it as its webview's in-process
// asset server; devserver/ serves it on loopback for development and e2e.
// It never touches credentials or the OS keychain — it only reads
// config.LibraryDir and the books/sidecars under it. See
// docs/adr/0003-reader-catalog-and-progress-storage.md for the catalog and
// progress design.
package reader

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/sidecar"
)

// platformSlugs are the on-disk platform subdirectory names grimoire sync
// writes into. Kept in sync with the slug list in cmd/status.go by hand —
// duplicating five strings is cheaper than a shared package for this.
var platformSlugs = []string{"manning", "pragprog", "casa-do-codigo", "humble-bundle", "leanpub"}

// readableExtensions are the formats the reader can render. EPUB and the
// Kindle formats (.mobi, .azw3) render through foliate-js, PDF through pdf.js
// (ADR-0005).
var readableExtensions = map[string]string{
	".epub": "epub",
	".pdf":  "pdf",
	".mobi": "mobi",
	".azw3": "azw3",
}

// Book is one entry in the derived catalog. The filesystem is the only
// source of truth — nothing here is persisted beyond the book file itself
// and, optionally, its sidecar.
type Book struct {
	// ID is "{platform-slug}/{filename}" — deterministic and stable across
	// restarts, but changes if the file is renamed. See resolvePath for how
	// it maps back to a validated on-disk path.
	ID string `json:"id"`
	// BookKey groups the formats of one title: "{platform-slug}/{filename
	// without extension}". grimoire sync names every format of a purchase
	// after the same sanitized title, so "Go_in_Action.epub" and
	// "Go_in_Action.pdf" are one Book on the Shelf (CONTEXT.md), while
	// progress stays per file (ID).
	BookKey string `json:"book_key"`
	// Title is the book's own declared title when it has one (EPUB, MOBI,
	// AZW3 — see metadata.go), else recovered from the filename.
	Title     string   `json:"title"`
	Authors   []string `json:"authors,omitempty"`
	Publisher string   `json:"publisher,omitempty"`
	// Platform is the directory slug (e.g. "manning"), always derived from
	// the directory a book was found in — the filesystem layout is
	// authoritative, a sidecar can never override it.
	Platform  string    `json:"platform"`
	Format    string    `json:"format"` // "epub" | "pdf" | "mobi" | "azw3"
	SizeBytes int64     `json:"size_bytes"`
	ModTime   time.Time `json:"mod_time"`
	// DownloadedAt is populated from the book's sidecar when one exists
	// (Manning MEAP only today). Empty for every other platform.
	DownloadedAt string `json:"downloaded_at,omitempty"`
}

// Scan walks libraryDir and returns every readable book it finds, sorted by
// title. A platform subdirectory that doesn't exist yet (never synced) is
// silently skipped, matching cmd/status.go's countLibraryBooks behaviour —
// this is a routine state, not an error.
func Scan(libraryDir string) ([]Book, error) {
	var books []Book
	for _, slug := range platformSlugs {
		dir := filepath.Join(libraryDir, slug)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // missing/unsynced platform dir — nothing to report
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue // skips .grimoire/ sidecar dir automatically
			}
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			format, ok := readableExtensions[ext]
			if !ok {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			bookPath := filepath.Join(dir, entry.Name())
			book := Book{
				ID:        bookIDForPath(slug, entry.Name()),
				BookKey:   slug + "/" + strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())),
				Title:     recoverTitle(entry.Name(), ext),
				Platform:  slug,
				Format:    format,
				SizeBytes: info.Size(),
				ModTime:   info.ModTime(),
			}
			if meta, err := sidecar.Load(bookPath); err == nil && meta != nil {
				book.DownloadedAt = meta.DownloadedAt
			}
			books = append(books, book)
		}
	}
	sort.Slice(books, func(i, j int) bool {
		return strings.ToLower(books[i].Title) < strings.ToLower(books[j].Title)
	})
	return books, nil
}

// recoverTitle best-effort reverses cmd/sync.go's sanitize(): the original
// title is gone the moment sanitize() drops a character, so this only
// undoes the one lossless part of that transform (space -> underscore) and
// strips the extension. No further clean-up (title-casing, etc.) is
// attempted — that would risk mangling titles that are legitimately
// capitalized in ways a heuristic can't tell apart from "needs fixing"
// (e.g. "gRPC", "eBay").
func recoverTitle(filename, ext string) string {
	base := strings.TrimSuffix(filename, ext)
	return strings.ReplaceAll(base, "_", " ")
}
