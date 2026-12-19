package reader

import (
	"path/filepath"
	"testing"
)

func writeEPUBWithOPF(t *testing.T, path, metadata string) {
	t.Helper()
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
  <metadata>` + metadata + `</metadata>
  <manifest></manifest>
</package>`
	writeTestEPUB(t, path, []epubFile{
		{"META-INF/container.xml", testContainerXML},
		{"OEBPS/content.opf", opf},
	})
}

func TestReadEPUBMetadataEPUB2Roles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.epub")
	writeEPUBWithOPF(t, path, `
    <dc:title>
      Functional   Programming
      in Go
    </dc:title>
    <dc:creator opf:role="aut">Ana Souza</dc:creator>
    <dc:creator>Bo Li</dc:creator>
    <dc:creator opf:role="edt">An Editor</dc:creator>
    <dc:publisher>Manning Publications</dc:publisher>`)

	md, err := ReadEPUBMetadata(path)
	if err != nil {
		t.Fatalf("ReadEPUBMetadata: %v", err)
	}
	if md.Title != "Functional Programming in Go" {
		t.Errorf("Title = %q, want whitespace collapsed", md.Title)
	}
	if len(md.Authors) != 2 || md.Authors[0] != "Ana Souza" || md.Authors[1] != "Bo Li" {
		t.Errorf("Authors = %q, want the aut and role-less creators, not the editor", md.Authors)
	}
	if md.Publisher != "Manning Publications" {
		t.Errorf("Publisher = %q", md.Publisher)
	}
}

func TestReadEPUBMetadataEPUB3Refines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.epub")
	writeEPUBWithOPF(t, path, `
    <dc:title>Rust in Action</dc:title>
    <dc:creator id="c1">Tim McNamara</dc:creator>
    <meta refines="#c1" property="role" scheme="marc:relators">aut</meta>
    <dc:creator id="c2">Some Illustrator</dc:creator>
    <meta refines="#c2" property="role" scheme="marc:relators">ill</meta>`)

	md, err := ReadEPUBMetadata(path)
	if err != nil {
		t.Fatalf("ReadEPUBMetadata: %v", err)
	}
	if len(md.Authors) != 1 || md.Authors[0] != "Tim McNamara" {
		t.Errorf("Authors = %q, want only the refined aut", md.Authors)
	}
	if md.Publisher != "" {
		t.Errorf("Publisher = %q, want empty", md.Publisher)
	}
}

func TestReadEPUBMetadataBrokenEPUB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.epub")
	writeTestEPUB(t, path, []epubFile{{"mimetype", "application/epub+zip"}})
	if _, err := ReadEPUBMetadata(path); err == nil {
		t.Error("want an error for an EPUB without container.xml")
	}
}

func TestReadMetadataSkipsPDF(t *testing.T) {
	md, err := readMetadata("/does/not/matter.pdf", "pdf")
	if err != nil || md.Title != "" || md.Authors != nil {
		t.Errorf("readMetadata(pdf) = %+v, %v; want empty and no error", md, err)
	}
}
