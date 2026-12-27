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
	// Finished holds when each Finished Book was marked so, by BookKey: a
	// Book state, not a file one (CONTEXT.md, ADR-0009). Stored, not derived
	// from progress, and kept until the user unmarks it.
	Finished map[string]string `json:"finished,omitempty"`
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
	Fraction *float64 `json:"fraction,omitempty"`
	// Chapter names the chapter Location is in, and ChapterMinutesLeft is
	// the reader's estimate of the time left in it — what the Shelf says
	// about the Book read last. Both describe Location, so a position saved
	// without them clears them.
	Chapter            string `json:"chapter,omitempty"`
	ChapterMinutesLeft *int   `json:"chapter_minutes_left,omitempty"`
	UpdatedAt          string `json:"updated_at,omitempty"`
	OpenedAt           string `json:"opened_at,omitempty"`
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
		return &Progress{Books: map[string]BookProgress{}, Finished: map[string]string{}}, nil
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
	if p.Finished == nil {
		p.Finished = map[string]string{}
	}
	return &p, nil
}

// saveProgress writes the whole Progress file atomically — an interrupted
// write can never corrupt the previously-good file.
func saveProgress(configDir string, p *Progress) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding reader progress: %w", err)
	}
	return writeFileAtomic(configDir, progressFileName, data)
}

// writeFileAtomic writes dir/name via a temp file in the same directory and
// a rename, exactly like sidecar.Save. os.CreateTemp defaults to mode 0600,
// which is what we want here too (not because this data is sensitive like
// credentials, but as a cheap, consistent default).
func writeFileAtomic(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*.json")
	if err != nil {
		return fmt.Errorf("creating temp file for %s: %w", name, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename succeeds

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", name, err)
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("finalizing %s: %w", name, err)
	}
	return nil
}
