package reader

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"
)

// annotationsFileName sits next to reader-progress.json: the reader's
// bookmarks, highlights and notes (ROADMAP item 10, v1.1), kept out of the
// Local Library like the rest of the Reader's own state (ADR-0003).
const annotationsFileName = "reader-annotations.json"

// Annotation is one bookmark or highlight in one file. Like progress, it
// belongs to the file (Book.ID), since a location only means something in
// the format it was taken in.
type Annotation struct {
	// ID is chosen by the client (a UUID), so edits can address it before
	// the server has seen it.
	ID string `json:"id"`
	// Kind is "bookmark" (a place) or "highlight" (a passage).
	Kind string `json:"kind"`
	// Location is opaque to the server: an EPUB CFI (a range for a
	// highlight), or a PDF page number.
	Location string `json:"location"`
	// Text is the highlighted passage, or for a bookmark a snippet of where
	// it points, shown in the list and the Markdown export.
	Text string `json:"text,omitempty"`
	// Note is the reader's own text.
	Note string `json:"note,omitempty"`
	// Color is a highlight's colour: "yellow", "green", "blue" or "pink".
	Color string `json:"color,omitempty"`
	// Chapter is the chapter label at Location, for grouping.
	Chapter string `json:"chapter,omitempty"`
	// Rects place a PDF highlight on its page (Location): the selection's
	// boxes as fractions of the page's width and height, so they hold at any
	// zoom. EPUB highlights are placed by their CFI instead.
	Rects     []Rect `json:"rects,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Rect is one box of a PDF highlight, in page fractions (0–1).
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// rectSlack tolerates rounding at the page edge.
const rectSlack = 0.001

func (r Rect) valid() bool {
	return r.X >= 0 && r.Y >= 0 && r.W > 0 && r.H > 0 &&
		r.X+r.W <= 1+rectSlack && r.Y+r.H <= 1+rectSlack
}

// annotationStore is the whole file: every file's annotations by book ID.
type annotationStore struct {
	Books map[string][]Annotation `json:"books"`
}

// Limits keep one malformed or hostile request from bloating the file the
// Reader rewrites on every save.
const (
	maxAnnotationsPerBook = 5000
	maxAnnotationIDLen    = 64
	maxLocationLen        = 2048
	maxAnnotationTextLen  = 4000
	maxNoteLen            = 20000
	maxChapterLen         = 500
	maxAnnotationsBody    = 8 << 20 // 8 MiB
	maxRects              = 500
)

var highlightColors = []string{"yellow", "green", "blue", "pink"}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func (a Annotation) validate() error {
	var errs []error
	if a.ID == "" || len(a.ID) > maxAnnotationIDLen {
		errs = append(errs, fmt.Errorf("id must be 1–%d characters", maxAnnotationIDLen))
	}
	errs = append(errs, oneOf("kind", a.Kind, "bookmark", "highlight"))
	if a.Location == "" || len(a.Location) > maxLocationLen {
		errs = append(errs, fmt.Errorf("location must be 1–%d bytes", maxLocationLen))
	}
	if runeLen(a.Text) > maxAnnotationTextLen {
		errs = append(errs, fmt.Errorf("text is over %d characters", maxAnnotationTextLen))
	}
	if runeLen(a.Note) > maxNoteLen {
		errs = append(errs, fmt.Errorf("note is over %d characters", maxNoteLen))
	}
	if runeLen(a.Chapter) > maxChapterLen {
		errs = append(errs, fmt.Errorf("chapter is over %d characters", maxChapterLen))
	}
	if len(a.Rects) > 0 {
		if a.Kind != "highlight" {
			errs = append(errs, errors.New("only highlights have rects"))
		}
		if len(a.Rects) > maxRects {
			errs = append(errs, fmt.Errorf("at most %d rects", maxRects))
		}
		for i, r := range a.Rects {
			if !r.valid() {
				errs = append(errs, fmt.Errorf("rect %d is outside the page", i))
				break
			}
		}
	}
	if a.Kind == "highlight" {
		errs = append(errs, oneOf("color", a.Color, highlightColors...))
	} else if a.Color != "" {
		errs = append(errs, errors.New("only highlights have a color"))
	}
	for field, ts := range map[string]string{"created_at": a.CreatedAt, "updated_at": a.UpdatedAt} {
		if _, err := time.Parse(time.RFC3339, ts); err != nil {
			errs = append(errs, fmt.Errorf("%s must be an RFC 3339 time", field))
		}
	}
	return errors.Join(errs...)
}

// validateAnnotations checks one file's whole list, as PUT replaces it.
func validateAnnotations(list []Annotation) error {
	if len(list) > maxAnnotationsPerBook {
		return fmt.Errorf("at most %d annotations per book", maxAnnotationsPerBook)
	}
	seen := make(map[string]bool, len(list))
	for i, a := range list {
		if err := a.validate(); err != nil {
			return fmt.Errorf("annotation %d: %w", i, err)
		}
		if seen[a.ID] {
			return fmt.Errorf("annotation %d: duplicate id %q", i, a.ID)
		}
		seen[a.ID] = true
	}
	return nil
}

// loadAnnotations reads the store. Missing means empty. Unlike settings, a
// corrupt file is an error rather than a silent reset: annotations are the
// reader's own writing, and starting over would overwrite them on the next
// save (NewServer keeps the Reader usable but annotations off — see
// Server.annotationsErr).
func loadAnnotations(configDir string) (*annotationStore, error) {
	path := filepath.Join(configDir, annotationsFileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &annotationStore{Books: map[string][]Annotation{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading reader annotations: %w", err)
	}
	var store annotationStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("parsing reader annotations %s: %w", path, err)
	}
	if store.Books == nil {
		store.Books = map[string][]Annotation{}
	}
	return &store, nil
}

func saveAnnotations(configDir string, store *annotationStore) error {
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding reader annotations: %w", err)
	}
	return writeFileAtomic(configDir, annotationsFileName, data)
}
