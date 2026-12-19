package reader

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// progressFileName lives in grimoire's own config directory (alongside
// config.toml/credentials.toml), not inside library_dir — it is the
// reader's own bookkeeping, not something that should clutter the folder
// the user actually browses for their books. See
// docs/adr/0003-reader-catalog-and-progress-storage.md.
const progressFileName = "reader-progress.json"

// Progress is the whole persisted state: reading position and "last
// opened" time for every book that has ever been opened in the reader,
// keyed by Book.ID. A book with no entry has simply never been opened.
type Progress struct {
	Books map[string]BookProgress `json:"books"`
}

// BookProgress is one book's reader state. Location and UpdatedAt track
// "continue reading" (only set once the reader actually reports a
// position); OpenedAt tracks "recently opened" independently, updated the
// moment a reader page mounts regardless of whether the user reads any
// further.
type BookProgress struct {
	Format   string `json:"format"` // "epub" | "pdf" — sanity-check on load, not authoritative
	Location string `json:"location,omitempty"`
	// Fraction is how far through the file Location is, 0–1, as the
	// reader reported it (foliate-js's fraction, or page/pages for PDF) —
	// the Shelf's progress bar. Absent for entries saved before it existed.
	Fraction  *float64 `json:"fraction,omitempty"`
	UpdatedAt string   `json:"updated_at,omitempty"`
	OpenedAt  string   `json:"opened_at,omitempty"`
}

func progressPath(configDir string) string {
	return filepath.Join(configDir, progressFileName)
}

// loadProgress reads the progress file for configDir. A missing file is not
// an error — it means "nothing has been opened yet" — mirroring
// sidecar.Load's "(nil, nil) for not-exist" contract.
func loadProgress(configDir string) (*Progress, error) {
	data, err := os.ReadFile(progressPath(configDir))
	if errors.Is(err, fs.ErrNotExist) {
		return &Progress{Books: map[string]BookProgress{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading reader progress: %w", err)
	}
	var p Progress
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parsing reader progress %s: %w", progressPath(configDir), err)
	}
	if p.Books == nil {
		p.Books = map[string]BookProgress{}
	}
	return &p, nil
}

// saveProgress writes the whole Progress file atomically (temp file in the
// same directory + rename), exactly like sidecar.Save — an interrupted
// write can never corrupt the previously-good file. os.CreateTemp defaults
// to mode 0600, which is what we want here too (not because progress data
// is sensitive like credentials, but as a cheap, consistent default).
func saveProgress(configDir string, p *Progress) error {
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}

	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding reader progress: %w", err)
	}

	final := progressPath(configDir)
	tmp, err := os.CreateTemp(configDir, ".tmp-*.json")
	if err != nil {
		return fmt.Errorf("creating temp reader progress file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename succeeds

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing reader progress: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing reader progress: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		return fmt.Errorf("finalizing reader progress: %w", err)
	}
	return nil
}
