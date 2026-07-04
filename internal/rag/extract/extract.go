// Package extract pulls plain, readable text out of ebook files, split into
// Sections (roughly one per chapter) so the RAG index can attribute each Chunk
// to a place in the book for citations.
//
// EPUB is supported natively (it is a ZIP of XHTML, so stdlib + x/net/html is
// enough). PDF is handled by a separate extractor; unknown extensions return
// ErrUnsupported so the caller can skip the file without failing the run.
package extract

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrUnsupported is returned for file types this package can't read. Callers
// treat it as "skip this book", not a fatal error.
var ErrUnsupported = errors.New("unsupported file type")

// Section is a titled span of a book's text — normally a chapter. The Title is
// best-effort (a heading in the document, else the source file name) and is
// only used as a human-readable citation label.
type Section struct {
	Title string
	Text  string
}

// File extracts the readable text of an ebook, dispatching on its extension.
func File(path string) ([]Section, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".epub":
		return epub(path)
	case ".pdf":
		return pdfSections(path)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, filepath.Ext(path))
	}
}
