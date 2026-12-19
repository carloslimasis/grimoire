package reader

import (
	"archive/zip"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// coverCacheDir holds one small JSON file per cached cover, keyed by book ID
// + mtime so a re-downloaded book (new mtime) naturally invalidates itself —
// nothing has to notice and evict anything.
const coverCacheDir = "reader-covers"

// maxCoverBytes caps how much of a single zip entry ExtractEPUBCover will
// read. grimoire only ever opens EPUBs the user downloaded themselves, but
// there's no reason to trust an internal zip entry's declared size any more
// than necessary for what is, after all, still attacker-adjacent input the
// moment it's served back out over HTTP.
const maxCoverBytes = 20 << 20 // 20 MiB

// errNoCover means "this book has no cover to serve" for any reason (wrong
// format, no cover declared, a malformed EPUB) — handleGetCover maps all of
// it to a plain 404, so callers never need to distinguish the cases.
var errNoCover = errors.New("no cover available")

// extContentTypes is checked before mime.TypeByExtension so cover responses
// don't depend on an OS mime.types file being present — the final Docker
// runtime image (M7) is a from-scratch/distroless base with no such file.
var extContentTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
}

// cachedCover is the on-disk cache entry. ContentType == "" marks a negative
// result (this book has no cover), so a book without one only ever gets its
// EPUB re-parsed once.
type cachedCover struct {
	ContentType string `json:"content_type"`
	DataBase64  string `json:"data_base64,omitempty"`
}

// ocfContainer models just enough of META-INF/container.xml to find the
// package document (.opf) — the one piece of EPUB's OCF container format
// this package cares about.
type ocfContainer struct {
	RootFiles struct {
		RootFile []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfile"`
	} `xml:"rootfiles"`
}

// opfPackage models just enough of the package document to find the cover
// image — under either convention in use in the wild: the EPUB3 manifest
// item property="cover-image", or the older EPUB2
// <meta name="cover" content="{manifest item id}"/> — and the Shelf's
// metadata (metadata.go). Field tags carry no namespace, so they match the
// dc:/opf: elements and attributes by local name.
type opfPackage struct {
	Metadata struct {
		Title   []string `xml:"title"`
		Creator []struct {
			ID    string `xml:"id,attr"`
			Role  string `xml:"role,attr"` // EPUB2 opf:role
			Value string `xml:",chardata"`
		} `xml:"creator"`
		Publisher []string `xml:"publisher"`
		Meta      []struct {
			Name     string `xml:"name,attr"`
			Content  string `xml:"content,attr"`
			Refines  string `xml:"refines,attr"`  // EPUB3 refinements...
			Property string `xml:"property,attr"` // ...e.g. property="role"
			Value    string `xml:",chardata"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Item []struct {
			ID         string `xml:"id,attr"`
			Href       string `xml:"href,attr"`
			MediaType  string `xml:"media-type,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"item"`
	} `xml:"manifest"`
}

// openEPUBPackage opens an EPUB and parses its package document. On
// success the caller owns (and must close) the returned zip reader.
func openEPUBPackage(bookPath string) (zr *zip.ReadCloser, opfPath string, pkg opfPackage, err error) {
	zr, err = zip.OpenReader(bookPath)
	if err != nil {
		return nil, "", pkg, err
	}
	var container ocfContainer
	if err = decodeZipXML(&zr.Reader, "META-INF/container.xml", &container); err == nil {
		if len(container.RootFiles.RootFile) == 0 {
			err = errors.New("container.xml names no package document")
		} else {
			opfPath = container.RootFiles.RootFile[0].FullPath
			err = decodeZipXML(&zr.Reader, opfPath, &pkg)
		}
	}
	if err != nil {
		zr.Close()
		return nil, "", pkg, err
	}
	return zr, opfPath, pkg, nil
}

// ExtractEPUBCover reads bookPath (an EPUB, which is a zip file) and returns
// its declared cover image. An EPUB with no declared cover, or one that
// fails to parse as a well-formed OCF container, returns errNoCover.
func ExtractEPUBCover(bookPath string) (data []byte, contentType string, err error) {
	zr, opfPath, pkg, err := openEPUBPackage(bookPath)
	if err != nil {
		return nil, "", errNoCover
	}
	defer zr.Close()

	href, mediaType := findCoverHref(pkg)
	if href == "" {
		return nil, "", errNoCover
	}
	coverPath := path.Join(path.Dir(opfPath), href)

	f, err := zr.Open(coverPath)
	if err != nil {
		return nil, "", errNoCover
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, maxCoverBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("reading cover image: %w", err)
	}
	if len(raw) > maxCoverBytes {
		return nil, "", fmt.Errorf("cover image exceeds %d bytes", maxCoverBytes)
	}

	if mediaType == "" {
		mediaType = extContentTypes[strings.ToLower(path.Ext(coverPath))]
	}
	if mediaType == "" {
		mediaType = mime.TypeByExtension(path.Ext(coverPath))
	}
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	return raw, mediaType, nil
}

func decodeZipXML(zr *zip.Reader, name string, v any) error {
	f, err := zr.Open(name)
	if err != nil {
		return fmt.Errorf("opening %s: %w", name, err)
	}
	defer f.Close()
	if err := xml.NewDecoder(f).Decode(v); err != nil {
		return fmt.Errorf("parsing %s: %w", name, err)
	}
	return nil
}

// findCoverHref returns the manifest href (and declared media-type, which
// may be empty) of pkg's cover image, or ("", "") if none is declared under
// either the EPUB3 or EPUB2 convention.
func findCoverHref(pkg opfPackage) (href, mediaType string) {
	for _, item := range pkg.Manifest.Item {
		for _, prop := range strings.Fields(item.Properties) {
			if prop == "cover-image" {
				return item.Href, item.MediaType
			}
		}
	}

	var coverID string
	for _, m := range pkg.Metadata.Meta {
		if m.Name == "cover" {
			coverID = m.Content
			break
		}
	}
	if coverID == "" {
		return "", ""
	}
	for _, item := range pkg.Manifest.Item {
		if item.ID == coverID {
			return item.Href, item.MediaType
		}
	}
	return "", ""
}

func coverCacheKey(id string, mtimeUnixNano int64) string {
	// The book ID already includes the platform slug and filename; mtime
	// makes the key change the moment the book is re-downloaded, which is
	// all the cache-invalidation this needs — no explicit eviction pass.
	safeID := strings.NewReplacer("/", "_", " ", "_").Replace(id)
	return fmt.Sprintf("%s-%d", safeID, mtimeUnixNano)
}

func coverCachePath(configDir, key string) string {
	return filepath.Join(configDir, coverCacheDir, key+".json")
}

func loadCachedCover(configDir, key string) (*cachedCover, error) {
	data, err := os.ReadFile(coverCachePath(configDir, key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading cached cover: %w", err)
	}
	var c cachedCover
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parsing cached cover %s: %w", coverCachePath(configDir, key), err)
	}
	return &c, nil
}

// saveCachedCover writes c atomically, same temp-file+rename pattern as
// progress.go and internal/sidecar.
func saveCachedCover(configDir, key string, c cachedCover) error {
	dir := filepath.Join(configDir, coverCacheDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating cover cache dir: %w", err)
	}

	data, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("encoding cached cover: %w", err)
	}

	final := coverCachePath(configDir, key)
	tmp, err := os.CreateTemp(dir, ".tmp-*.json")
	if err != nil {
		return fmt.Errorf("creating temp cover cache file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing cached cover: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing cached cover: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		return fmt.Errorf("finalizing cached cover: %w", err)
	}
	return nil
}

// coverFor returns book's cover image, using the on-disk cache when
// present. PDFs are rejected immediately without touching the cache or the
// filesystem beyond that — see docs/adr/0003 for why PDF cover generation
// happens client-side instead.
func (s *Server) coverFor(book Book) (data []byte, contentType string, err error) {
	extract := ExtractEPUBCover
	switch book.Format {
	case "epub":
	case "mobi", "azw3":
		extract = ExtractMOBICover
	default:
		return nil, "", errNoCover
	}

	key := coverCacheKey(book.ID, book.ModTime.UnixNano())
	cached, err := loadCachedCover(s.configDir, key)
	if err != nil {
		return nil, "", err
	}
	if cached != nil {
		if cached.ContentType == "" {
			return nil, "", errNoCover
		}
		raw, decErr := base64.StdEncoding.DecodeString(cached.DataBase64)
		if decErr != nil {
			return nil, "", fmt.Errorf("decoding cached cover: %w", decErr)
		}
		return raw, cached.ContentType, nil
	}

	bookPath, err := resolvePath(s.libraryDir, book.ID)
	if err != nil {
		return nil, "", errNoCover
	}

	raw, contentType, extractErr := extract(bookPath)
	if extractErr != nil {
		_ = saveCachedCover(s.configDir, key, cachedCover{}) // negative cache
		return nil, "", errNoCover
	}
	_ = saveCachedCover(s.configDir, key, cachedCover{
		ContentType: contentType,
		DataBase64:  base64.StdEncoding.EncodeToString(raw),
	})
	return raw, contentType, nil
}
