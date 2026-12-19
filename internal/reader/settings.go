package reader

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// settingsFileName sits next to reader-progress.json in grimoire's config
// directory: the Reader's own preferences, shared by the desktop app and
// `grimoire reader` (ADR-0004), never inside the Local Library.
const settingsFileName = "reader-settings.json"

// Settings is everything the Reader remembers about how the user likes to
// read. Typography is global — one look for every reflowable book (ROADMAP
// item 10); per-book PDF view state will live alongside it.
type Settings struct {
	Typography Typography `json:"typography"`
}

// Typography is how reflowable books (EPUB, MOBI, AZW3) are laid out. The
// string fields are closed sets validated by validate; the frontend owns
// what each value means visually (web/src/lib/readerSettings.ts).
type Typography struct {
	// Font is "publisher" (the book's own fonts), "serif" or "sans".
	Font string `json:"font"`
	// FontSize is a percentage of the book's base size.
	FontSize int `json:"font_size"`
	// LineHeight is a unitless CSS line-height.
	LineHeight float64 `json:"line_height"`
	// Margins is "narrow", "normal" or "wide".
	Margins string `json:"margins"`
	Justify bool   `json:"justify"`
	// Flow is "paginated" or "scrolled".
	Flow string `json:"flow"`
	// Spread is "auto" (two columns when the window is wide enough) or
	// "single".
	Spread string `json:"spread"`
	// Theme is the page colour: "auto" (follows the app's light/dark mode),
	// "light", "sepia" or "dark".
	Theme string `json:"theme"`
}

// DefaultSettings is what a first run — or a missing/unreadable field —
// reads with.
func DefaultSettings() Settings {
	return Settings{Typography: Typography{
		Font:       "serif",
		FontSize:   100,
		LineHeight: 1.7,
		Margins:    "normal",
		Justify:    false,
		Flow:       "paginated",
		Spread:     "auto",
		Theme:      "auto",
	}}
}

const (
	minFontSize   = 70
	maxFontSize   = 200
	minLineHeight = 1.0
	maxLineHeight = 2.5
)

func oneOf(field, value string, allowed ...string) error {
	if !slices.Contains(allowed, value) {
		return fmt.Errorf("%s must be one of %v, got %q", field, allowed, value)
	}
	return nil
}

func (s Settings) validate() error {
	t := s.Typography
	if err := errors.Join(
		oneOf("font", t.Font, "publisher", "serif", "sans"),
		oneOf("margins", t.Margins, "narrow", "normal", "wide"),
		oneOf("flow", t.Flow, "paginated", "scrolled"),
		oneOf("spread", t.Spread, "auto", "single"),
		oneOf("theme", t.Theme, "auto", "light", "sepia", "dark"),
	); err != nil {
		return err
	}
	if t.FontSize < minFontSize || t.FontSize > maxFontSize {
		return fmt.Errorf("font_size must be %d–%d, got %d", minFontSize, maxFontSize, t.FontSize)
	}
	if t.LineHeight < minLineHeight || t.LineHeight > maxLineHeight {
		return fmt.Errorf("line_height must be %g–%g, got %g", minLineHeight, maxLineHeight, t.LineHeight)
	}
	return nil
}

// loadSettings reads configDir's settings file. A missing file means
// defaults; so does a file that no longer validates (say, written by a newer
// version with values this one doesn't know) — preferences are never worth
// refusing to start over.
func loadSettings(configDir string) (Settings, error) {
	data, err := os.ReadFile(filepath.Join(configDir, settingsFileName))
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultSettings(), nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("reading reader settings: %w", err)
	}
	// Decoding over the defaults keeps them for any field the file lacks.
	s := DefaultSettings()
	if err := json.Unmarshal(data, &s); err != nil || s.validate() != nil {
		return DefaultSettings(), nil
	}
	return s, nil
}

// saveSettings writes the settings file atomically (temp file + rename), the
// same way saveProgress does.
func saveSettings(configDir string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding reader settings: %w", err)
	}
	return writeFileAtomic(configDir, settingsFileName, data)
}
