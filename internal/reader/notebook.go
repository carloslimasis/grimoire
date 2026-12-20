package reader

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// A Notebook (CONTEXT.md, ADR-0008) is the Markdown file holding every
// highlight and note of one Book, written into the user's Vault Folder.
// The Reader owns only the region between the two markers — Obsidian
// comments, hidden in reading view — and a handful of frontmatter keys;
// everything else in the file is the user's.
const (
	notebookStart = "%% grimoire:start %%"
	notebookEnd   = "%% grimoire:end %%"
	// notebookBookKey is the frontmatter property that makes a Markdown file
	// a Notebook, and says which Book it belongs to.
	notebookBookKey = "grimoire_book"
)

// errNotebookMarkers means a Notebook no longer has exactly one start marker
// followed by one end marker; the Reader refuses to guess where its region
// is rather than risk the user's text.
var errNotebookMarkers = errors.New("the grimoire:start / grimoire:end markers are missing or duplicated")

// notebookBook is what a Notebook says about its Book.
type notebookBook struct {
	Key       string // Book.BookKey
	Title     string
	Authors   []string
	Publisher string
	Platform  string
	// Finished is the date the Book was marked Finished (YYYY-MM-DD), or ""
	// (ADR-0009); written as the "finished" key, removed when unmarked.
	Finished string
}

// finishedEntry is the "finished" frontmatter entry, or none.
func finishedEntry(date string) []string {
	if date == "" {
		return nil
	}
	return []string{"finished: " + date}
}

// notebookFile is one file of the Book with its highlights, in reading order.
type notebookFile struct {
	Format     string
	Highlights []Annotation
}

// notebookHighlights picks the highlights out of one file's annotations, in
// reading order. Bookmarks stay in the Reader (ADR-0008).
func notebookHighlights(list []Annotation) []Annotation {
	out := make([]Annotation, 0, len(list))
	for _, a := range list {
		if a.Kind == "highlight" {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b Annotation) int {
		if c := compareLocations(a.Location, b.Location); c != 0 {
			return c
		}
		return strings.Compare(a.CreatedAt, b.CreatedAt)
	})
	return out
}

var blockIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// renderNotebookRegion is the Reader's part of a Notebook, markers included:
// the title, then each highlight as a quote with its block ID and note,
// grouped by chapter. When more than one format of the Book has highlights,
// each gets its own section — an EPUB position and a PDF page can't be put
// in one reading order.
func renderNotebookRegion(book notebookBook, files []notebookFile) string {
	withHighlights := make([]notebookFile, 0, len(files))
	for _, f := range files {
		if len(f.Highlights) > 0 {
			withHighlights = append(withHighlights, f)
		}
	}
	chapterLevel := "##"
	if len(withHighlights) > 1 {
		chapterLevel = "###"
	}

	blocks := []string{notebookStart, "# " + oneLine(book.Title)}
	if len(book.Authors) > 0 {
		blocks = append(blocks, "*"+oneLine(strings.Join(book.Authors, ", "))+"*")
	}
	for _, f := range withHighlights {
		if len(withHighlights) > 1 {
			blocks = append(blocks, "## "+strings.ToUpper(f.Format))
		}
		chapter := ""
		for _, a := range f.Highlights {
			if a.Chapter != "" && a.Chapter != chapter {
				chapter = a.Chapter
				blocks = append(blocks, chapterLevel+" "+oneLine(chapter))
			}
			blocks = append(blocks, quote(a.Text))
			// On a line of its own after the quote, the block ID names the
			// quote: [[Title#^id]] links to the passage from any note, and
			// stays valid across rewrites since it is the annotation's own ID.
			if blockIDPattern.MatchString(a.ID) {
				blocks = append(blocks, "^"+a.ID)
			}
			if note := strings.TrimSpace(a.Note); note != "" {
				blocks = append(blocks, neutralizeMarkers(note))
			}
		}
	}
	blocks = append(blocks, notebookEnd)
	return neutralizeTemplater(strings.Join(blocks, "\n\n")) + "\n"
}

func quote(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		text = "…"
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		l = strings.TrimRight(l, " \t\r")
		if l == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + l
		}
	}
	return strings.Join(lines, "\n")
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// neutralizeTemplater keeps the Obsidian plugin Templater from running a
// book's text as code. With its "Trigger on new file creation" setting on,
// Templater executes every <% … %> tag in a new, non-empty Markdown file —
// a Notebook the Reader has just created included — so a highlight quoting
// ERB, JSP or EJS would run as JavaScript in the vault. A zero-width joiner
// between "<" and "%" breaks the tag and still reads as "<%". The
// frontmatter needs no such care: yamlString writes "<" as \u003c.
func neutralizeTemplater(s string) string {
	return strings.ReplaceAll(s, "<%", "<\u200d%")
}

// neutralizeMarkers keeps a note from closing the region early: a line that
// is exactly a marker gets a zero-width joiner inside "grimoire:".
func neutralizeMarkers(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if t := strings.TrimSpace(l); t == notebookStart || t == notebookEnd {
			lines[i] = strings.Replace(l, "grimoire:", "grimoire\u200d:", 1)
		}
	}
	return strings.Join(lines, "\n")
}

// newNotebook is a whole Notebook as first written: frontmatter, then the
// Reader's region. It is also what "Download .md" gives.
func newNotebook(book notebookBook, files []notebookFile, updated string) string {
	fm := []string{"---"}
	fm = append(fm, yamlScalar("title", book.Title)...)
	fm = append(fm, yamlList("authors", book.Authors)...)
	if book.Publisher != "" {
		fm = append(fm, yamlScalar("publisher", book.Publisher)...)
	}
	fm = append(fm, yamlScalar("platform", book.Platform)...)
	fm = append(fm, yamlScalar(notebookBookKey, book.Key)...)
	fm = append(fm, "tags:", "  - book")
	fm = append(fm, finishedEntry(book.Finished)...)
	fm = append(fm, yamlScalar("updated", updated)...)
	fm = append(fm, "---", "")
	return strings.Join(fm, "\n") + "\n" + renderNotebookRegion(book, files)
}

// yamlString quotes s as a YAML double-quoted scalar. JSON's escapes are a
// subset of YAML's, so a JSON string is a valid one.
func yamlString(s string) string {
	b, _ := json.Marshal(s) // a string always marshals
	return string(b)
}

func yamlScalar(key, value string) []string {
	return []string{key + ": " + yamlString(value)}
}

func yamlList(key string, values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := []string{key + ":"}
	for _, v := range values {
		out = append(out, "  - "+yamlString(v))
	}
	return out
}

// updateNotebook puts a freshly rendered region into an existing Notebook.
// changed is false when the region is already up to date, in which case the
// file should be left alone — no rewrite, no new "updated" time, nothing for
// iCloud to sync. Otherwise the Reader's own frontmatter keys are refreshed
// and every other key, and everything outside the region, is kept as is.
func updateNotebook(content string, book notebookBook, region, updated string) (updatedContent string, changed bool, err error) {
	lines := strings.Split(content, "\n")
	start, end := -1, -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case notebookStart:
			if start != -1 {
				return "", false, errNotebookMarkers
			}
			start = i
		case notebookEnd:
			if end != -1 {
				return "", false, errNotebookMarkers
			}
			end = i
		}
	}
	if start == -1 || end == -1 || end < start {
		return "", false, errNotebookMarkers
	}
	regionLines := strings.Split(strings.TrimSuffix(region, "\n"), "\n")
	old := make([]string, 0, end-start+1)
	for _, l := range lines[start : end+1] {
		old = append(old, strings.TrimRight(l, "\r"))
	}
	if slices.Equal(old, regionLines) && slices.Equal(frontmatterValue(lines, "finished"), finishedEntry(book.Finished)) {
		return content, false, nil
	}
	out := slices.Concat(lines[:start], regionLines, lines[end+1:])
	out = setFrontmatter(out, "finished", finishedEntry(book.Finished))
	out = setFrontmatter(out, "title", yamlScalar("title", book.Title))
	out = setFrontmatter(out, "authors", yamlList("authors", book.Authors))
	out = setFrontmatter(out, notebookBookKey, yamlScalar(notebookBookKey, book.Key))
	out = setFrontmatter(out, "updated", yamlScalar("updated", updated))
	return strings.Join(out, "\n"), true, nil
}

// frontmatterEnd is the index of the line closing the frontmatter that opens
// lines, or -1 when there is none.
func frontmatterEnd(lines []string) int {
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r") != "---" {
		return -1
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r") == "---" {
			return i
		}
	}
	return -1
}

// frontmatterEntry finds the top-level key in the frontmatter that ends at
// line fmEnd: the span of its line and any continuation lines (indented, or
// list items), as [from, to).
func frontmatterEntry(lines []string, fmEnd int, key string) (from, to int, ok bool) {
	for i := 1; i < fmEnd; i++ {
		k, _, ok := strings.Cut(lines[i], ":")
		if !ok || k != key {
			continue
		}
		j := i + 1
		for j < fmEnd && isContinuation(lines[j]) {
			j++
		}
		return i, j, true
	}
	return 0, 0, false
}

// frontmatterValue is one top-level key's entry (its lines), or nil.
func frontmatterValue(lines []string, key string) []string {
	fmEnd := frontmatterEnd(lines)
	if fmEnd == -1 {
		return nil
	}
	from, to, ok := frontmatterEntry(lines, fmEnd, key)
	if !ok {
		return nil
	}
	out := make([]string, 0, to-from)
	for _, l := range lines[from:to] {
		out = append(out, strings.TrimRight(l, "\r"))
	}
	return out
}

func isContinuation(line string) bool {
	return line != "" && (line[0] == ' ' || line[0] == '\t' || line[0] == '-')
}

// setFrontmatter replaces (or adds, at the end) one top-level key's entry
// with entry; an empty entry removes the key. Lines with no frontmatter are
// returned unchanged.
func setFrontmatter(lines []string, key string, entry []string) []string {
	fmEnd := frontmatterEnd(lines)
	if fmEnd == -1 {
		return lines
	}
	if from, to, ok := frontmatterEntry(lines, fmEnd, key); ok {
		return slices.Concat(lines[:from], entry, lines[to:])
	}
	return slices.Concat(lines[:fmEnd], entry, lines[fmEnd:])
}

// notebookKeyOf reads the grimoire_book property from the frontmatter at the
// top of content: the Book a Notebook belongs to, or "" if content isn't a
// Notebook.
func notebookKeyOf(content string) string {
	lines := strings.Split(content, "\n")
	fmEnd := frontmatterEnd(lines)
	if fmEnd == -1 {
		return ""
	}
	from, _, ok := frontmatterEntry(lines, fmEnd, notebookBookKey)
	if !ok {
		return ""
	}
	_, v, _ := strings.Cut(lines[from], ":")
	return yamlUnquote(strings.TrimSpace(strings.TrimRight(v, "\r")))
}

func yamlUnquote(v string) string {
	switch {
	case len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"':
		if s, err := strconv.Unquote(v); err == nil {
			return s
		}
		return v[1 : len(v)-1]
	case len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'':
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	}
	return v
}

// maxNotebookNameLen keeps a Notebook's file name well under every file
// system's limit, with room for a " (Platform) 2" suffix and ".md".
const maxNotebookNameLen = 120

// notebookFileName is a Book title made safe as an Obsidian note name on
// every OS: no path separators, nothing Obsidian treats as link syntax
// (# ^ [ ] |), nothing Windows forbids, no leading dot (hidden).
func notebookFileName(title string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`\/:*?"<>|#^[]`, r) {
			return ' '
		}
		return r
	}, title)
	clean = strings.TrimLeft(oneLine(clean), ". ")
	if r := []rune(clean); len(r) > maxNotebookNameLen {
		clean = strings.TrimSpace(string(r[:maxNotebookNameLen]))
	}
	return clean
}

// notebookName is the file name for a new Notebook: the title, then the
// Platform when that name is taken, then a counter.
func notebookName(title, platform string, taken func(name string) bool) (string, error) {
	base := notebookFileName(title)
	if base == "" {
		base = "Untitled"
	}
	candidates := []string{base, fmt.Sprintf("%s (%s)", base, platformName(platform))}
	for n := 2; n <= 100; n++ {
		candidates = append(candidates, fmt.Sprintf("%s (%s) %d", base, platformName(platform), n))
	}
	for _, c := range candidates {
		if name := c + ".md"; !taken(name) {
			return name, nil
		}
	}
	return "", fmt.Errorf("no free file name for %q", title)
}

// platformNames are the Platforms' display names, for a Notebook's file name.
// Mirrors web/src/lib/platforms.ts.
var platformNames = map[string]string{
	"manning":        "Manning",
	"pragprog":       "Pragprog",
	"casa-do-codigo": "Casa do Código",
	"humble-bundle":  "Humble Bundle",
	"leanpub":        "Leanpub",
}

func platformName(slug string) string {
	if name, ok := platformNames[slug]; ok {
		return name
	}
	return slug
}
