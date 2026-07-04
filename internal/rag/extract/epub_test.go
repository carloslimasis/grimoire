package extract

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeEPUB builds a minimal but valid EPUB on disk from the given XHTML
// documents (in spine order) and returns its path.
func writeEPUB(t *testing.T, docs []struct{ name, xhtml string }) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.epub")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)

	var manifest, spine strings.Builder
	for i, d := range docs {
		id := "c" + string(rune('0'+i))
		manifest.WriteString(`<item id="` + id + `" href="` + d.name + `" media-type="application/xhtml+xml"/>`)
		spine.WriteString(`<itemref idref="` + id + `"/>`)
	}

	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"OEBPS/content.opf": `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest>` + manifest.String() + `</manifest>
  <spine>` + spine.String() + `</spine>
</package>`,
	}
	for _, d := range docs {
		files["OEBPS/"+d.name] = d.xhtml
	}

	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEPUBExtractsSectionsInSpineOrder(t *testing.T) {
	path := writeEPUB(t, []struct{ name, xhtml string }{
		{"ch1.xhtml", `<html><head><title>ignored</title><style>.x{}</style></head>
			<body><h1>Getting Started</h1><p>Hello world of Go.</p><script>var x=1;</script></body></html>`},
		{"ch2.xhtml", `<html><body><h2>Advanced Topics</h2><p>Concurrency and channels.</p></body></html>`},
	})

	sections, err := File(path)
	if err != nil {
		t.Fatalf("File: %v", err)
	}
	if len(sections) != 2 {
		t.Fatalf("want 2 sections, got %d", len(sections))
	}
	if sections[0].Title != "Getting Started" || sections[1].Title != "Advanced Topics" {
		t.Errorf("wrong titles: %q, %q", sections[0].Title, sections[1].Title)
	}
	if !strings.Contains(sections[0].Text, "Hello world of Go") {
		t.Errorf("chapter 1 text missing body: %q", sections[0].Text)
	}
	// script/style content must not leak into the extracted text.
	if strings.Contains(sections[0].Text, "var x") || strings.Contains(sections[0].Text, ".x{}") {
		t.Errorf("script/style leaked into text: %q", sections[0].Text)
	}
}

func TestFileUnsupportedExtension(t *testing.T) {
	_, err := File("/tmp/whatever.mobi")
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("want ErrUnsupported, got %v", err)
	}
}

func TestPDFReportedUnsupported(t *testing.T) {
	// Phase 3 not implemented yet; a PDF path must report unsupported (so the
	// indexer skips it) rather than panic or claim success.
	_, err := File("/tmp/book.pdf")
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("want ErrUnsupported for pdf, got %v", err)
	}
}
