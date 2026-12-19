package reader

import (
	"strings"
)

// Metadata is what the Shelf shows about a book beyond its file: the
// title, authors and publisher the book declares about itself (ADR-0004's
// "real metadata, not external enrichment"). Any field may be empty — the
// catalog then falls back to the filename-derived title.
type Metadata struct {
	Title     string
	Authors   []string
	Publisher string
}

// readMetadata dispatches on the catalog format. PDFs return nothing: their
// Info dictionary is frequently absent or junk ("Microsoft Word - ch1.docx"),
// and the store's own filename is a better title; a PDF that has an EPUB
// sibling shows the EPUB's metadata on the Shelf anyway.
func readMetadata(bookPath, format string) (Metadata, error) {
	switch format {
	case "epub":
		return ReadEPUBMetadata(bookPath)
	case "mobi", "azw3":
		return ReadMOBIMetadata(bookPath)
	default:
		return Metadata{}, nil
	}
}

// ReadEPUBMetadata returns an EPUB's dc:title, its authors and dc:publisher.
// dc:creator entries count as authors unless they declare another role —
// EPUB2's opf:role attribute, or an EPUB3 <meta refines="#id"
// property="role"> — such as an editor ("edt") or illustrator ("ill").
func ReadEPUBMetadata(bookPath string) (Metadata, error) {
	zr, _, pkg, err := openEPUBPackage(bookPath)
	if err != nil {
		return Metadata{}, err
	}
	zr.Close()

	md := pkg.Metadata
	roles := map[string]string{}
	for _, m := range md.Meta {
		if m.Property == "role" && strings.HasPrefix(m.Refines, "#") {
			roles[strings.TrimPrefix(m.Refines, "#")] = strings.TrimSpace(m.Value)
		}
	}

	var out Metadata
	for _, t := range md.Title {
		if out.Title = cleanText(t); out.Title != "" {
			break
		}
	}
	for _, c := range md.Creator {
		role := c.Role
		if r, ok := roles[c.ID]; ok && c.ID != "" {
			role = r
		}
		if role != "" && role != "aut" {
			continue
		}
		if name := cleanText(c.Value); name != "" {
			out.Authors = append(out.Authors, name)
		}
	}
	for _, p := range md.Publisher {
		if out.Publisher = cleanText(p); out.Publisher != "" {
			break
		}
	}
	return out, nil
}

// cleanText collapses runs of whitespace (titles often carry the line breaks
// of the XML they were typed into) and trims the ends.
func cleanText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
