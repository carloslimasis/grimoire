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
// directory: the Reader's own preferences (ADR-0004), never inside the Local
// Library.
const settingsFileName = "reader-settings.json"

// Settings is everything the Reader remembers about how the user likes to
// read. Typography is global — one look for every reflowable book; a PDF's
// zoom and layout are per book (ROADMAP item 10), since PDFs differ in page
// size and design.
type Settings struct {
	Typography Typography `json:"typography"`
	// Language is the Interface Language (CONTEXT.md): "auto" (follow the
	// operating system), "pt-BR" or "en".
	Language string `json:"language"`
	// PDF holds each PDF's own view, keyed by book ID. A PDF without an
	// entry opens fitted to the window's width, one page at a time.
	PDF map[string]PDFView `json:"pdf,omitempty"`
	// Shelf is how the Shelf is sorted and grouped (ROADMAP item 12). Its
	// filters and search are deliberately not kept: a forgotten filter hides
	// books.
	Shelf ShelfView `json:"shelf"`
	// VaultDir is the Vault Folder (CONTEXT.md): the absolute path of the
	// folder in the user's Obsidian vault the Reader keeps Notebooks in.
	// Empty means Notebooks are off. See vault.go and ADR-0008.
	VaultDir string `json:"vault_dir,omitempty"`
}

// ShelfView is the Shelf's remembered sort and grouping.
type ShelfView struct {
	// Sort is "recent", "title", "author" or "added".
	Sort string `json:"sort"`
	// Group is "none" or "platform".
	Group string `json:"group"`
}

func (v ShelfView) validate() error {
	return errors.Join(
		oneOf("sort", v.Sort, "recent", "title", "author", "added"),
		oneOf("group", v.Group, "none", "platform"),
	)
}

// PDFView is how one PDF is shown.
type PDFView struct {
	// Fit is "width" or "page" (follow the window), or "custom" (Scale).
	Fit string `json:"fit"`
	// Scale is the zoom for Fit "custom", 1 being the PDF's own size.
	Scale float64 `json:"scale"`
	// Layout is "paged" (one page at a time) or "scroll" (continuous).
	Layout string `json:"layout"`
	// OriginalColors keeps the pages as printed instead of following the
	// reader's dark or sepia theme (ROADMAP item 12): for PDFs heavy with
	// pictures, which inverting spoils.
	OriginalColors bool `json:"original_colors,omitempty"`
}

const (
	minPDFScale = 0.25
	maxPDFScale = 5.0
)

func (v PDFView) validate() error {
	if err := errors.Join(
		oneOf("fit", v.Fit, "width", "page", "custom"),
		oneOf("layout", v.Layout, "paged", "scroll"),
	); err != nil {
		return err
	}
	if v.Fit == "custom" && (v.Scale < minPDFScale || v.Scale > maxPDFScale) {
		return fmt.Errorf("scale must be %g–%g, got %g", minPDFScale, maxPDFScale, v.Scale)
	}
	return nil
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
	return Settings{Language: "auto", Shelf: ShelfView{Sort: "recent", Group: "none"}, Typography: Typography{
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

func validateLanguage(language string) error {
	return oneOf("language", language, "auto", "pt-BR", "en")
}

func oneOf(field, value string, allowed ...string) error {
	if !slices.Contains(allowed, value) {
		return fmt.Errorf("%s must be one of %v, got %q", field, allowed, value)
	}
	return nil
}

func (t Typography) validate() error {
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
// defaults; so does typography that no longer validates (say, written by a
// newer version with values this one doesn't know), and a PDF entry that
// doesn't is dropped on its own — preferences are never worth refusing to
// start over.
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
	if err := json.Unmarshal(data, &s); err != nil {
		return DefaultSettings(), nil
	}
	if s.Typography.validate() != nil {
		s.Typography = DefaultSettings().Typography
	}
	if validateLanguage(s.Language) != nil {
		s.Language = DefaultSettings().Language
	}
	if s.Shelf.validate() != nil {
		s.Shelf = DefaultSettings().Shelf
	}
	for id, v := range s.PDF {
		if v.validate() != nil {
			delete(s.PDF, id)
		}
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
