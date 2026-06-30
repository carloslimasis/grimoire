// Package sidecar persists per-book Edition metadata next to each downloaded
// file, so a later Sync can tell whether the copy on disk is still the current
// Edition on its Platform.
//
// One JSON file per book lives in a hidden ".grimoire/" subdirectory of the
// book's own directory:
//
//	~/Books/grimoire/manning/
//	  .grimoire/
//	    Designing_Data-Intensive_Applications.epub.json
//	  Designing_Data-Intensive_Applications.epub
//
// Only Platforms that expose an Edition signal write Sidecars; the rest never
// create a ".grimoire/" directory. A missing or unreadable Sidecar is treated
// as "Edition unknown" (Load returns nil), so the next Sync re-downloads and
// rewrites it — the feature is self-healing. See ADR-0002.
package sidecar

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// dirName is the hidden subdirectory holding sidecars within a book directory.
const dirName = ".grimoire"

// Meta is the content of one Sidecar file. EditionSignal is an opaque,
// per-Platform marker (Manning uses its licenses "lastUpdated" timestamp);
// Sync compares it for equality only and never interprets its format, so a
// future Platform can use an ETag or version string without schema changes.
type Meta struct {
	Platform      string `json:"platform"`
	BookID        string `json:"book_id"`
	Format        string `json:"format"`
	EditionSignal string `json:"edition_signal"`
	DownloadedAt  string `json:"downloaded_at"` // RFC 3339
}

// Path returns the sidecar path for a book file. It does not touch the disk.
func Path(bookPath string) string {
	return filepath.Join(filepath.Dir(bookPath), dirName, filepath.Base(bookPath)+".json")
}

// Load reads the Sidecar for bookPath. A missing sidecar is not an error: it
// returns (nil, nil) to signal "Edition unknown". An error is returned only
// for a real I/O or JSON failure (e.g. a corrupt file), which the caller may
// also choose to treat as unknown.
func Load(bookPath string) (*Meta, error) {
	data, err := os.ReadFile(Path(bookPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading sidecar: %w", err)
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing sidecar %s: %w", Path(bookPath), err)
	}
	return &m, nil
}

// Save writes the Sidecar for bookPath, creating the .grimoire/ directory as
// needed. The write is atomic (temp file + rename) so an interrupted Sync
// never leaves a half-written sidecar that would later fail to parse.
func Save(bookPath string, m Meta) error {
	dir := filepath.Join(filepath.Dir(bookPath), dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating sidecar dir: %w", err)
	}

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding sidecar: %w", err)
	}

	final := Path(bookPath)
	tmp, err := os.CreateTemp(dir, ".tmp-*.json")
	if err != nil {
		return fmt.Errorf("creating temp sidecar: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename succeeds

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing sidecar: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing sidecar: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		return fmt.Errorf("finalizing sidecar: %w", err)
	}
	return nil
}
