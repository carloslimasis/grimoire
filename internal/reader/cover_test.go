package reader

import (
	"archive/zip"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type epubFile struct {
	name string
	data string
}

func writeTestEPUB(t *testing.T, path string, files []epubFile) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for _, ef := range files {
		w, err := zw.Create(ef.name)
		if err != nil {
			t.Fatalf("zip create %s: %v", ef.name, err)
		}
		if _, err := w.Write([]byte(ef.data)); err != nil {
			t.Fatalf("zip write %s: %v", ef.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
}

const testContainerXML = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`

func TestExtractEPUBCoverEPUB3Property(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf">
  <metadata></metadata>
  <manifest>
    <item id="cover-img" href="images/cover.jpg" media-type="image/jpeg" properties="cover-image"/>
  </manifest>
</package>`
	writeTestEPUB(t, path, []epubFile{
		{"META-INF/container.xml", testContainerXML},
		{"OEBPS/content.opf", opf},
		{"OEBPS/images/cover.jpg", "fake-jpeg-bytes"},
	})

	data, contentType, err := ExtractEPUBCover(path)
	if err != nil {
		t.Fatalf("ExtractEPUBCover: %v", err)
	}
	if string(data) != "fake-jpeg-bytes" {
		t.Errorf("data = %q, want the cover bytes", data)
	}
	if contentType != "image/jpeg" {
		t.Errorf("contentType = %q, want image/jpeg", contentType)
	}
}

func TestExtractEPUBCoverEPUB2Meta(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf">
  <metadata>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="cover-img" href="cover.png" media-type="image/png"/>
    <item id="chapter1" href="chapter1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
</package>`
	writeTestEPUB(t, path, []epubFile{
		{"META-INF/container.xml", testContainerXML},
		{"OEBPS/content.opf", opf},
		{"OEBPS/cover.png", "fake-png-bytes"},
	})

	data, contentType, err := ExtractEPUBCover(path)
	if err != nil {
		t.Fatalf("ExtractEPUBCover: %v", err)
	}
	if string(data) != "fake-png-bytes" {
		t.Errorf("data = %q, want the cover bytes", data)
	}
	if contentType != "image/png" {
		t.Errorf("contentType = %q, want image/png", contentType)
	}
}

func TestExtractEPUBCoverNoCoverDeclared(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf">
  <metadata></metadata>
  <manifest>
    <item id="chapter1" href="chapter1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
</package>`
	writeTestEPUB(t, path, []epubFile{
		{"META-INF/container.xml", testContainerXML},
		{"OEBPS/content.opf", opf},
	})

	_, _, err := ExtractEPUBCover(path)
	if !errors.Is(err, errNoCover) {
		t.Fatalf("err = %v, want errNoCover", err)
	}
}

func TestExtractEPUBCoverMalformedEPUB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	// Missing META-INF/container.xml entirely.
	writeTestEPUB(t, path, []epubFile{
		{"OEBPS/content.opf", "<package></package>"},
	})

	_, _, err := ExtractEPUBCover(path)
	if !errors.Is(err, errNoCover) {
		t.Fatalf("err = %v, want errNoCover", err)
	}
}

func TestExtractEPUBCoverNotAZipFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(path, []byte("not a zip file"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, _, err := ExtractEPUBCover(path)
	if !errors.Is(err, errNoCover) {
		t.Fatalf("err = %v, want errNoCover", err)
	}
}

func TestHandleGetCoverPDFAlways404(t *testing.T) {
	srv, dir, configDir := newTestServer(t)
	mustWriteFile(t, filepath.Join(dir, "leanpub", "Some_Book.pdf"), "pdf-bytes")
	if err := srv.rescan(); err != nil {
		t.Fatalf("rescan: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books/cover/leanpub/Some_Book.pdf")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for a PDF cover", resp.StatusCode)
	}

	entries, _ := os.ReadDir(filepath.Join(configDir, coverCacheDir))
	if len(entries) != 0 {
		t.Errorf("a PDF cover request should never create a cache file, found %v", entries)
	}
}

func TestHandleGetCoverEPUBWithCover(t *testing.T) {
	srv, dir, _ := newTestServer(t)
	// newTestServer's seeded manning/Real_Book.epub is plain text, not a
	// real EPUB — add a proper one here instead.
	path := filepath.Join(dir, "manning", "Cover_Book.epub")
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf">
  <metadata></metadata>
  <manifest>
    <item id="cover-img" href="cover.jpg" media-type="image/jpeg" properties="cover-image"/>
  </manifest>
</package>`
	writeTestEPUB(t, path, []epubFile{
		{"META-INF/container.xml", testContainerXML},
		{"OEBPS/content.opf", opf},
		{"OEBPS/cover.jpg", "fake-jpeg-bytes"},
	})
	if err := srv.rescan(); err != nil {
		t.Fatalf("rescan: %v", err)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books/cover/manning/Cover_Book.epub")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type = %q, want image/jpeg", ct)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	if string(body) != "fake-jpeg-bytes" {
		t.Errorf("body = %q, want the cover bytes", body)
	}
}

// TestHandleGetCoverIsCachedAfterSourceRemoved proves the second response
// really came from the cache: the source EPUB is deleted between requests,
// so a correct 200 with the right bytes is only possible if nothing tried
// to re-read the (now-missing) file.
func TestHandleGetCoverIsCachedAfterSourceRemoved(t *testing.T) {
	srv, dir, configDir := newTestServer(t)
	path := filepath.Join(dir, "manning", "Cover_Book2.epub")
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf">
  <metadata></metadata>
  <manifest>
    <item id="cover-img" href="cover.jpg" media-type="image/jpeg" properties="cover-image"/>
  </manifest>
</package>`
	writeTestEPUB(t, path, []epubFile{
		{"META-INF/container.xml", testContainerXML},
		{"OEBPS/content.opf", opf},
		{"OEBPS/cover.jpg", "fake-jpeg-bytes-2"},
	})
	if err := srv.rescan(); err != nil {
		t.Fatalf("rescan: %v", err)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp1, err := http.Get(ts.URL + "/api/books/cover/manning/Cover_Book2.epub")
	if err != nil {
		t.Fatalf("GET (populate): %v", err)
	}
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp1.StatusCode)
	}

	entries, err := os.ReadDir(filepath.Join(configDir, coverCacheDir))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected exactly one cache file after the first request, got %v (err %v)", entries, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("removing source epub: %v", err)
	}

	resp2, err := http.Get(ts.URL + "/api/books/cover/manning/Cover_Book2.epub")
	if err != nil {
		t.Fatalf("GET (cached): %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (served from cache)", resp2.StatusCode)
	}
	body, err := io.ReadAll(resp2.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	if string(body) != "fake-jpeg-bytes-2" {
		t.Errorf("body = %q, want the cached cover bytes even though the source file is gone", body)
	}
}

func TestHandleGetCoverNegativeCacheWritesMarker(t *testing.T) {
	srv, _, configDir := newTestServer(t)
	// manning/Real_Book.epub (seeded by newTestServer) is plain text, not a
	// real EPUB — ExtractEPUBCover fails to parse it, exercising the
	// negative-cache path.
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/books/cover/manning/Real_Book.epub")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (no cover declared / unparsable epub)", resp.StatusCode)
	}

	entries, err := os.ReadDir(filepath.Join(configDir, coverCacheDir))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected a negative-cache file to be written, got %v (err %v)", entries, err)
	}
}
