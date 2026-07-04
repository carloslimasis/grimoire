package extract

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// epub reads an EPUB container and returns one Section per spine document, in
// reading order. It follows the standard EPUB path: META-INF/container.xml
// points at the OPF package file, whose <manifest> maps ids to hrefs and whose
// <spine> lists the reading order.
func epub(epubPath string) ([]Section, error) {
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, fmt.Errorf("opening epub: %w", err)
	}
	defer zr.Close()

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	opfPath, err := rootfilePath(files)
	if err != nil {
		return nil, err
	}

	manifest, spine, err := parseOPF(files, opfPath)
	if err != nil {
		return nil, err
	}

	opfDir := path.Dir(opfPath)
	var sections []Section
	for _, idref := range spine {
		href, ok := manifest[idref]
		if !ok {
			continue
		}
		// hrefs are relative to the OPF file's directory.
		docPath := href
		if opfDir != "." && opfDir != "" {
			docPath = path.Join(opfDir, href)
		}
		f, ok := files[docPath]
		if !ok {
			continue
		}
		title, text, err := extractXHTML(f)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", docPath, err)
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		if title == "" {
			title = titleFromHref(href)
		}
		sections = append(sections, Section{Title: title, Text: text})
	}

	if len(sections) == 0 {
		return nil, fmt.Errorf("no readable text found in %s", epubPath)
	}
	return sections, nil
}

type container struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

func rootfilePath(files map[string]*zip.File) (string, error) {
	f, ok := files["META-INF/container.xml"]
	if !ok {
		return "", fmt.Errorf("epub missing META-INF/container.xml")
	}
	data, err := readZip(f)
	if err != nil {
		return "", err
	}
	var c container
	if err := xml.Unmarshal(data, &c); err != nil {
		return "", fmt.Errorf("parsing container.xml: %w", err)
	}
	if len(c.Rootfiles) == 0 || c.Rootfiles[0].FullPath == "" {
		return "", fmt.Errorf("epub container.xml lists no rootfile")
	}
	return c.Rootfiles[0].FullPath, nil
}

type opf struct {
	Items []struct {
		ID   string `xml:"id,attr"`
		Href string `xml:"href,attr"`
	} `xml:"manifest>item"`
	Spine []struct {
		IDRef string `xml:"idref,attr"`
	} `xml:"spine>itemref"`
}

// parseOPF returns the manifest (id → href) and the spine (ordered id list).
func parseOPF(files map[string]*zip.File, opfPath string) (manifest map[string]string, spine []string, err error) {
	f, ok := files[opfPath]
	if !ok {
		return nil, nil, fmt.Errorf("epub missing package file %s", opfPath)
	}
	data, err := readZip(f)
	if err != nil {
		return nil, nil, err
	}
	var p opf
	if err := xml.Unmarshal(data, &p); err != nil {
		return nil, nil, fmt.Errorf("parsing %s: %w", opfPath, err)
	}
	manifest = make(map[string]string, len(p.Items))
	for _, it := range p.Items {
		manifest[it.ID] = it.Href
	}
	spine = make([]string, 0, len(p.Spine))
	for _, s := range p.Spine {
		spine = append(spine, s.IDRef)
	}
	return manifest, spine, nil
}

// extractXHTML returns the first heading (as a section title) and the visible
// body text of an XHTML document, with runs of whitespace collapsed.
func extractXHTML(f *zip.File) (title, text string, err error) {
	rc, err := f.Open()
	if err != nil {
		return "", "", err
	}
	defer rc.Close()

	doc, err := html.Parse(rc)
	if err != nil {
		return "", "", err
	}

	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Script, atom.Style, atom.Head:
				return // never user-visible text
			case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
				if title == "" {
					title = strings.TrimSpace(nodeText(n))
				}
			}
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteString(" ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	return title, collapseSpaces(b.String()), nil
}

// nodeText returns the concatenated text of a node's subtree (used for headings).
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return collapseSpaces(b.String())
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func titleFromHref(href string) string {
	base := path.Base(href)
	base = strings.TrimSuffix(base, path.Ext(base))
	base = strings.NewReplacer("_", " ", "-", " ").Replace(base)
	return collapseSpaces(base)
}

func readZip(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
