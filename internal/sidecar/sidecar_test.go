package sidecar

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPath(t *testing.T) {
	book := filepath.Join("lib", "manning", "Designing_Data.epub")
	want := filepath.Join("lib", "manning", ".grimoire", "Designing_Data.epub.json")
	if got := Path(book); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func TestLoadMissingIsUnknown(t *testing.T) {
	book := filepath.Join(t.TempDir(), "Absent.epub")
	m, err := Load(book)
	if err != nil {
		t.Fatalf("Load of absent sidecar should not error, got %v", err)
	}
	if m != nil {
		t.Errorf("Load of absent sidecar should be nil, got %+v", m)
	}
}

func TestSaveThenLoadRoundTrip(t *testing.T) {
	book := filepath.Join(t.TempDir(), "manning", "Book.epub")
	if err := os.MkdirAll(filepath.Dir(book), 0o755); err != nil {
		t.Fatal(err)
	}

	want := Meta{
		Platform:      "manning",
		BookID:        "999",
		Format:        "epub",
		EditionSignal: "2025-04-12T14:23:01Z",
		DownloadedAt:  "2026-06-26T03:00:00Z",
	}
	if err := Save(book, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// The sidecar must land in the hidden subdir, not next to the book.
	if _, err := os.Stat(Path(book)); err != nil {
		t.Fatalf("sidecar not at expected path: %v", err)
	}

	got, err := Load(book)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got == nil {
		t.Fatal("Load returned nil after Save")
	}
	if *got != want {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", *got, want)
	}
}

func TestSaveOverwritesExisting(t *testing.T) {
	book := filepath.Join(t.TempDir(), "Book.pdf")

	if err := Save(book, Meta{EditionSignal: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := Save(book, Meta{EditionSignal: "new"}); err != nil {
		t.Fatal(err)
	}

	got, err := Load(book)
	if err != nil || got == nil {
		t.Fatalf("Load after overwrite: %v (got=%v)", err, got)
	}
	if got.EditionSignal != "new" {
		t.Errorf("EditionSignal = %q, want %q", got.EditionSignal, "new")
	}
}

func TestLoadCorruptReturnsError(t *testing.T) {
	book := filepath.Join(t.TempDir(), "Book.epub")
	if err := os.MkdirAll(filepath.Dir(Path(book)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(book), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(book); err == nil {
		t.Error("Load of corrupt sidecar should return an error")
	}
}
