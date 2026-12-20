package reader

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCompareLocations(t *testing.T) {
	ordered := []string{
		"epubcfi(/6/2!/4/2/1:5)",
		"epubcfi(/6/4!/4,/2/1:0,/2/1:9)",
		"epubcfi(/6/4[ch2]!/4/2/1:30)",
		"epubcfi(/6/4!/4/10/1:0)",
		"epubcfi(/6/12!/4/2/1:0)",
	}
	for i := range ordered {
		for j := range ordered {
			got := compareLocations(ordered[i], ordered[j])
			if (i < j && got >= 0) || (i > j && got <= 0) || (i == j && got != 0) {
				t.Errorf("compare(%s, %s) = %d", ordered[i], ordered[j], got)
			}
		}
	}
	if compareLocations("9", "10") >= 0 {
		t.Error("PDF pages must compare numerically")
	}
	if compareLocations("not a cfi", "epubcfi(/6/2!/4)") == 0 {
		t.Error("unparseable locations must still be ordered")
	}
}

func testBook() notebookBook {
	return notebookBook{
		Key: "manning/Go_in_Action", Title: "Go in Action",
		Authors: []string{"Ana Souza", "Bo Li"}, Publisher: "Manning", Platform: "manning",
	}
}

func hl(id, loc, chapter, text, note string) Annotation {
	return Annotation{ID: id, Kind: "highlight", Location: loc, Chapter: chapter, Text: text, Note: note, Color: "yellow", CreatedAt: "2026-12-19T10:00:00Z"}
}

func TestRenderNotebookRegion(t *testing.T) {
	list := []Annotation{
		hl("b", "epubcfi(/6/4!/4/2/1:0)", "Two", "second\n\nparagraph", ""),
		{ID: "bm", Kind: "bookmark", Location: "epubcfi(/6/2!/4/2/1:0)", Note: "a bookmark note"},
		hl("a", "epubcfi(/6/2!/4/2/1:0)", "One", "first", "  my thought  "),
	}
	got := renderNotebookRegion(testBook(), []notebookFile{{Format: "epub", Highlights: notebookHighlights(list)}})
	want := strings.Join([]string{
		notebookStart,
		"# Go in Action",
		"*Ana Souza, Bo Li*",
		"## One",
		"> first",
		"^a",
		"my thought",
		"## Two",
		"> second\n>\n> paragraph",
		"^b",
		notebookEnd,
	}, "\n\n") + "\n"
	if got != want {
		t.Errorf("region:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderNotebookRegionSectionsPerFormat(t *testing.T) {
	got := renderNotebookRegion(testBook(), []notebookFile{
		{Format: "epub", Highlights: []Annotation{hl("a", "epubcfi(/6/2!/4)", "One", "e", "")}},
		{Format: "mobi"}, // no highlights: no section
		{Format: "pdf", Highlights: []Annotation{hl("b", "3", "One", "p", "")}},
	})
	for _, want := range []string{"## EPUB\n\n### One\n\n> e", "## PDF\n\n### One\n\n> p"} {
		if !strings.Contains(got, want) {
			t.Errorf("region lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "MOBI") {
		t.Error("a format without highlights got a section")
	}
}

func TestRenderNotebookRegionNeutralizesMarkersAndOddIDs(t *testing.T) {
	got := renderNotebookRegion(testBook(), []notebookFile{{Format: "epub", Highlights: []Annotation{
		hl("not a block id!", "epubcfi(/6/2!/4)", "", "t", "before\n"+notebookEnd+"\nafter"),
	}}})
	if strings.Count(got, notebookEnd) != 1 {
		t.Errorf("a note closed the region early:\n%s", got)
	}
	if strings.Contains(got, "^not") {
		t.Error("an ID that isn't a valid block ID was written as one")
	}
}

func TestNotebookNeutralizesTemplaterTags(t *testing.T) {
	book := testBook()
	book.Title = "ERB <% in depth"
	book.Authors = []string{"<%= author %>"}
	book.Publisher = "<%* pub %>"
	got := newNotebook(book, []notebookFile{{Format: "epub", Highlights: []Annotation{
		hl("a1", "epubcfi(/6/2!/4)", "<% chapter %>", "<%= user.name %>", "try <%* tR += 1 %>"),
	}}}, "2026-12-19T10:00:00Z")
	if strings.Contains(got, "<%") {
		t.Errorf("a Templater tag survived, Templater would run it:\n%s", got)
	}
	if !strings.Contains(got, "> <\u200d%= user.name %>") {
		t.Errorf("the highlight lost its text:\n%s", got)
	}
	if key := notebookKeyOf(got); key != book.Key {
		t.Errorf("notebookKeyOf = %q, want %q", key, book.Key)
	}
}

func TestNewNotebookFrontmatter(t *testing.T) {
	book := testBook()
	book.Title = `Say "hi": a guide`
	got := newNotebook(book, nil, "2026-12-19T10:00:00Z")
	for _, want := range []string{
		"---\ntitle: \"Say \\\"hi\\\": a guide\"\n",
		"authors:\n  - \"Ana Souza\"\n  - \"Bo Li\"\n",
		"platform: \"manning\"\n",
		"grimoire_book: \"manning/Go_in_Action\"\n",
		"tags:\n  - book\n",
		"updated: \"2026-12-19T10:00:00Z\"\n---\n\n" + notebookStart,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("notebook lacks %q:\n%s", want, got)
		}
	}
	if key := notebookKeyOf(got); key != book.Key {
		t.Errorf("notebookKeyOf = %q, want %q", key, book.Key)
	}
}

func TestUpdateNotebookKeepsTheUsersText(t *testing.T) {
	book := testBook()
	first := newNotebook(book, nil, "2026-12-19T10:00:00Z")
	// The user adds a property, a top and a bottom of their own.
	edited := strings.Replace(first, "tags:", "rating: 4\nstatus: reading\ntags:", 1)
	edited = strings.Replace(edited, notebookStart, "My summary.\n\n"+notebookStart, 1)
	edited += "\nMy closing thoughts.\n"

	region := renderNotebookRegion(book, []notebookFile{{Format: "epub", Highlights: []Annotation{hl("a", "epubcfi(/6/2!/4)", "", "new", "")}}})
	got, changed, err := updateNotebook(edited, book, region, "2026-12-20T09:00:00Z")
	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v", changed, err)
	}
	for _, want := range []string{"rating: 4\nstatus: reading\n", "My summary.\n\n" + notebookStart, "> new", notebookEnd + "\n\nMy closing thoughts.\n", `updated: "2026-12-20T09:00:00Z"`} {
		if !strings.Contains(got, want) {
			t.Errorf("updated notebook lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "2026-12-19T10:00:00Z") {
		t.Error("the old updated time is still there")
	}

	again, changed, err := updateNotebook(got, book, region, "2026-12-21T09:00:00Z")
	if err != nil || changed || again != got {
		t.Errorf("an unchanged region rewrote the file: changed = %v, err = %v", changed, err)
	}
}

func TestNotebookFinishedKey(t *testing.T) {
	book := testBook()
	book.Finished = "2026-12-19"
	first := newNotebook(book, nil, "2026-12-19T10:00:00Z")
	if !strings.Contains(first, "tags:\n  - book\nfinished: 2026-12-19\nupdated:") {
		t.Fatalf("new Notebook lacks the finished key:\n%s", first)
	}
	region := renderNotebookRegion(book, nil)
	if _, changed, _ := updateNotebook(first, book, region, "2026-12-20T09:00:00Z"); changed {
		t.Error("nothing changed, yet the Notebook would be rewritten")
	}
	// Unmarking alone is a change, and removes the key.
	book.Finished = ""
	got, changed, err := updateNotebook(first, book, region, "2026-12-20T09:00:00Z")
	if err != nil || !changed || strings.Contains(got, "finished:") {
		t.Errorf("changed = %v, err = %v:\n%s", changed, err, got)
	}
}

func TestUpdateNotebookRefreshesAuthors(t *testing.T) {
	book := testBook()
	content := newNotebook(book, nil, "2026-12-19T10:00:00Z")
	book.Authors = []string{"Cy Twombly"}
	got, _, err := updateNotebook(content, book, renderNotebookRegion(book, nil), "2026-12-20T09:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "authors:\n  - \"Cy Twombly\"\npublisher:") || strings.Contains(got, "Bo Li") {
		t.Errorf("authors not replaced in place:\n%s", got)
	}
}

func TestUpdateNotebookRefusesBrokenMarkers(t *testing.T) {
	book := testBook()
	region := renderNotebookRegion(book, nil)
	good := newNotebook(book, nil, "2026-12-19T10:00:00Z")
	for name, content := range map[string]string{
		"no end":     strings.Replace(good, notebookEnd, "", 1),
		"no start":   strings.Replace(good, notebookStart, "", 1),
		"two ends":   good + notebookEnd + "\n",
		"reversed":   "---\ngrimoire_book: x\n---\n" + notebookEnd + "\n" + notebookStart + "\n",
		"no markers": "---\ngrimoire_book: x\n---\nhello\n",
	} {
		if _, _, err := updateNotebook(content, book, region, "t"); !errors.Is(err, errNotebookMarkers) {
			t.Errorf("%s: err = %v, want errNotebookMarkers", name, err)
		}
	}
}

func TestNotebookKeyOf(t *testing.T) {
	for content, want := range map[string]string{
		"---\ngrimoire_book: manning/A\n---\n":         "manning/A",
		"---\ngrimoire_book: 'it''s/A'\n---\n":         "it's/A",
		"---\r\ngrimoire_book: \"x/B\"\r\n---\r\n":     "x/B",
		"---\ntitle: x\n---\ngrimoire_book: manning/A": "",
		"no frontmatter\ngrimoire_book: manning/A":     "",
		"---\ntitle: x\n":                              "",
	} {
		if got := notebookKeyOf(content); got != want {
			t.Errorf("notebookKeyOf(%q) = %q, want %q", content, got, want)
		}
	}
}

func TestNotebookName(t *testing.T) {
	if got := notebookFileName(`..A/B: C? [d] #e ^f|g`); got != "A B C d e f g" {
		t.Errorf("notebookFileName = %q", got)
	}
	taken := []string{"Go.md", "Go (Manning).md"}
	got, err := notebookName("Go", "manning", func(n string) bool { return slices.Contains(taken, n) })
	if err != nil || got != "Go (Manning) 2.md" {
		t.Errorf("notebookName = %q, %v", got, err)
	}
	if got, _ := notebookName("///", "leanpub", func(string) bool { return false }); got != "Untitled.md" {
		t.Errorf("an empty title gave %q", got)
	}
}
