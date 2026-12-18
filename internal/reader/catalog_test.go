package reader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/carloslimasis/grimoire/internal/sidecar"
)

func TestScan(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, filepath.Join(dir, "manning", "Designing_Data-Intensive_Applications.epub"), "epub-bytes")
	mustWriteFile(t, filepath.Join(dir, "manning", "Some_Book.pdf"), "pdf-bytes")
	mustWriteFile(t, filepath.Join(dir, "manning", "Old_Format.mobi"), "mobi-bytes")
	mustWriteFile(t, filepath.Join(dir, "manning", "Kindle_Book.azw3"), "azw3-bytes")
	mustWriteFile(t, filepath.Join(dir, "manning", "notes.txt"), "not a book")
	mustWriteFile(t, filepath.Join(dir, "leanpub", "Another_One.epub"), "epub-bytes-2")
	// casa-do-codigo, pragprog, humble-bundle directories intentionally absent
	// (never synced) — Scan must not error on that.

	sidecarBookPath := filepath.Join(dir, "manning", "Designing_Data-Intensive_Applications.epub")
	if err := sidecar.Save(sidecarBookPath, sidecar.Meta{
		Platform:      "manning",
		BookID:        "abc123",
		Format:        "epub",
		EditionSignal: "2024-01-01",
		DownloadedAt:  "2024-01-02T00:00:00Z",
	}); err != nil {
		t.Fatalf("writing sidecar: %v", err)
	}

	books, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(books) != 5 {
		t.Fatalf("got %d books, want 5 (epub, pdf, mobi, azw3; not .txt): %+v", len(books), books)
	}

	byID := make(map[string]Book, len(books))
	for _, b := range books {
		byID[b.ID] = b
	}

	ddia, ok := byID["manning/Designing_Data-Intensive_Applications.epub"]
	if !ok {
		t.Fatalf("missing expected book in catalog: %+v", books)
	}
	if ddia.Title != "Designing Data-Intensive Applications" {
		t.Errorf("title = %q, want recovered spaces", ddia.Title)
	}
	if ddia.Platform != "manning" || ddia.Format != "epub" {
		t.Errorf("platform/format = %q/%q, want manning/epub", ddia.Platform, ddia.Format)
	}
	if ddia.DownloadedAt != "2024-01-02T00:00:00Z" {
		t.Errorf("DownloadedAt = %q, want sidecar value merged in", ddia.DownloadedAt)
	}

	someBook, ok := byID["manning/Some_Book.pdf"]
	if !ok {
		t.Fatalf("missing manning/Some_Book.pdf in catalog: %+v", books)
	}
	if someBook.DownloadedAt != "" {
		t.Errorf("DownloadedAt = %q, want empty (no sidecar)", someBook.DownloadedAt)
	}

	for id, format := range map[string]string{
		"manning/Old_Format.mobi":  "mobi",
		"manning/Kindle_Book.azw3": "azw3",
	} {
		b, ok := byID[id]
		if !ok {
			t.Errorf("missing %s in catalog: %+v", id, books)
			continue
		}
		if b.Format != format {
			t.Errorf("%s format = %q, want %q", id, b.Format, format)
		}
	}
}

func TestScanMissingLibraryDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	books, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan on a missing library dir should not error, got: %v", err)
	}
	if len(books) != 0 {
		t.Fatalf("got %d books from a missing library dir, want 0", len(books))
	}
}

func TestScanSortsByTitleCaseInsensitively(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, filepath.Join(dir, "manning", "Zebra_Book.epub"), "x")
	mustWriteFile(t, filepath.Join(dir, "manning", "apple_Book.epub"), "x")

	books, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(books) != 2 || books[0].Title != "apple Book" || books[1].Title != "Zebra Book" {
		t.Fatalf("Scan did not sort case-insensitively by title: %+v", books)
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}
