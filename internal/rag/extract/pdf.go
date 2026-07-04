package extract

import "fmt"

// pdfSections is a placeholder for PDF text extraction (roadmap Phase 3). EPUB
// is trivial to extract; PDF needs a heavier dependency and is noisier, so it
// is deferred. Until then PDFs are reported as unsupported and the indexer
// skips them rather than failing the run.
func pdfSections(path string) ([]Section, error) {
	return nil, fmt.Errorf("%w: PDF extraction not implemented yet (EPUB only for now)", ErrUnsupported)
}
