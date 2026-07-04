package rag

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
)

// writeMiniEPUB writes a one-chapter EPUB at {dir}/{name} and returns its path.
func writeMiniEPUB(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"OEBPS/content.opf":      `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><manifest><item id="c0" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c0"/></spine></package>`,
		"OEBPS/ch1.xhtml":        `<html><body><h1>Chapter</h1><p>` + body + `</p></body></html>`,
	}
	for n, c := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func newTestIndexer(t *testing.T, libraryDir, indexDir string) (*Store, *Indexer) {
	t.Helper()
	store, err := OpenStore(indexDir, keywordEmbed("go", "retry", "backoff"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ix, err := NewIndexer(store, libraryDir, indexDir)
	if err != nil {
		t.Fatalf("NewIndexer: %v", err)
	}
	return store, ix
}

func TestIndexerIndexesSkipsAndPrunes(t *testing.T) {
	lib := t.TempDir()
	idx := t.TempDir()
	bookPath := writeMiniEPUB(t, filepath.Join(lib, "manning"), "Retry_In_Go.epub", "retry with backoff in go")

	store, ix := newTestIndexer(t, lib, idx)
	ctx := context.Background()

	// First run indexes the one book.
	stats, err := ix.Run(ctx, "", Progress{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.Indexed != 1 || stats.Chunks < 1 {
		t.Fatalf("first run stats = %+v, want Indexed=1 Chunks>=1", stats)
	}
	if store.Count() < 1 {
		t.Fatalf("store empty after indexing")
	}

	// A fresh Indexer over the same manifest+index should skip the unchanged book.
	_, ix2 := newTestIndexer(t, lib, idx)
	stats, err = ix2.Run(ctx, "", Progress{})
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if stats.Indexed != 0 || stats.Skipped != 1 {
		t.Fatalf("second run stats = %+v, want Indexed=0 Skipped=1", stats)
	}

	// Changing the file (new size → new signature) triggers a re-index.
	writeMiniEPUB(t, filepath.Join(lib, "manning"), "Retry_In_Go.epub", "retry with exponential backoff in go, expanded edition")
	_, ix3 := newTestIndexer(t, lib, idx)
	stats, err = ix3.Run(ctx, "", Progress{})
	if err != nil {
		t.Fatalf("third Run: %v", err)
	}
	if stats.Indexed != 1 {
		t.Fatalf("third run stats = %+v, want Indexed=1 after change", stats)
	}

	// Removing the book from disk prunes it from the index.
	if err := os.Remove(bookPath); err != nil {
		t.Fatal(err)
	}
	store4, ix4 := newTestIndexer(t, lib, idx)
	stats, err = ix4.Run(ctx, "", Progress{})
	if err != nil {
		t.Fatalf("fourth Run: %v", err)
	}
	if stats.Pruned != 1 {
		t.Fatalf("fourth run stats = %+v, want Pruned=1", stats)
	}
	if store4.Count() != 0 {
		t.Fatalf("store not empty after prune: %d", store4.Count())
	}
}

func TestIndexerMissingLibrary(t *testing.T) {
	_, ix := newTestIndexer(t, filepath.Join(t.TempDir(), "nope"), t.TempDir())
	if _, err := ix.Run(context.Background(), "", Progress{}); err == nil {
		t.Fatal("expected error for missing library directory")
	}
}
