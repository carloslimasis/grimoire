package reader

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const annotationsURL = "/api/books/annotations/manning/Real_Book.epub"

func highlight(id string) Annotation {
	return Annotation{
		ID:        id,
		Kind:      "highlight",
		Location:  "epubcfi(/6/4!/4/2,/1:0,/1:12)",
		Text:      "a passage",
		Note:      "why it matters",
		Color:     "yellow",
		Chapter:   "Chapter One",
		CreatedAt: "2026-12-19T10:00:00Z",
		UpdatedAt: "2026-12-19T10:05:00Z",
	}
}

func bookmark(id string) Annotation {
	return Annotation{
		ID:        id,
		Kind:      "bookmark",
		Location:  "epubcfi(/6/4!/4/8/1:0)",
		CreatedAt: "2026-12-19T10:00:00Z",
		UpdatedAt: "2026-12-19T10:00:00Z",
	}
}

func putAnnotations(t *testing.T, url, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+annotationsURL, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT annotations: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func getAnnotations(t *testing.T, url string) []Annotation {
	t.Helper()
	resp, err := http.Get(url + annotationsURL)
	if err != nil {
		t.Fatalf("GET annotations: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET annotations status = %d", resp.StatusCode)
	}
	var list []Annotation
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	return list
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAnnotationsStartEmpty(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + annotationsURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw) != "[]" {
		t.Errorf("body = %s, want [] (never null)", raw)
	}
}

func TestAnnotationsPersistAcrossRestart(t *testing.T) {
	srv, libraryDir, configDir := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	want := []Annotation{highlight("h1"), bookmark("b1")}
	if code := putAnnotations(t, ts.URL, mustJSON(t, want)); code != http.StatusNoContent {
		t.Fatalf("PUT status = %d, want 204", code)
	}
	ts.Close()

	srv2, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	got := getAnnotations(t, ts2.URL)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("after restart got %+v, want %+v", got, want)
	}
}

func TestPutAnnotationsEmptyListRemovesTheEntry(t *testing.T) {
	srv, _, configDir := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{bookmark("b1")}))
	if code := putAnnotations(t, ts.URL, "[]"); code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
	store, err := loadAnnotations(configDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Books["manning/Real_Book.epub"]; ok {
		t.Error("an emptied book still has an entry in the file")
	}
}

func TestPutAnnotationsRejectsInvalid(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	mutate := func(f func(*Annotation)) string {
		a := highlight("h1")
		f(&a)
		return mustJSON(t, []Annotation{a})
	}
	cases := map[string]string{
		"not json":            "nope",
		"object, not list":    mustJSON(t, highlight("h1")),
		"unknown field":       `[{"id":"x","kind":"bookmark","location":"1","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z","extra":1}]`,
		"missing id":          mutate(func(a *Annotation) { a.ID = "" }),
		"unknown kind":        mutate(func(a *Annotation) { a.Kind = "scribble" }),
		"empty location":      mutate(func(a *Annotation) { a.Location = "" }),
		"unknown color":       mutate(func(a *Annotation) { a.Color = "neon" }),
		"bookmark with color": mustJSON(t, []Annotation{func() Annotation { b := bookmark("b"); b.Color = "yellow"; return b }()}),
		"bad timestamp":       mutate(func(a *Annotation) { a.CreatedAt = "yesterday" }),
		"note too long":       mutate(func(a *Annotation) { a.Note = strings.Repeat("é", maxNoteLen+1) }),
		"duplicate ids":       mustJSON(t, []Annotation{bookmark("same"), bookmark("same")}),
		"rect off the page":   mutate(func(a *Annotation) { a.Rects = []Rect{{X: 0.9, Y: 0.1, W: 0.2, H: 0.05}} }),
		"empty rect":          mutate(func(a *Annotation) { a.Rects = []Rect{{X: 0.1, Y: 0.1, W: 0, H: 0.05}} }),
		"bookmark with rects": mustJSON(t, []Annotation{func() Annotation { b := bookmark("b"); b.Rects = []Rect{{X: 0, Y: 0, W: 1, H: 1}}; return b }()}),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if code := putAnnotations(t, ts.URL, body); code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", code)
			}
		})
	}
	if got := getAnnotations(t, ts.URL); len(got) != 0 {
		t.Errorf("rejected PUTs stored %+v", got)
	}
}

func TestPutAnnotationsRejectsTooMany(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	list := make([]Annotation, maxAnnotationsPerBook+1)
	for i := range list {
		list[i] = bookmark(fmt.Sprintf("b%d", i))
	}
	if code := putAnnotations(t, ts.URL, mustJSON(t, list)); code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", code)
	}
}

func TestAnnotationsUnknownBook404s(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/books/annotations/manning/Nope.epub")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}

// A corrupt file is the reader's own writing at risk: the Reader still
// opens, but annotations are unavailable and the file is never overwritten.
func TestCorruptAnnotationsFileIsNeverOverwritten(t *testing.T) {
	libraryDir, configDir := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(libraryDir, "manning", "Real_Book.epub"), "epub-bytes")
	path := filepath.Join(configDir, annotationsFileName)
	mustWriteFile(t, path, "{not json")
	srv, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer: %v (the Reader must still open)", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + annotationsURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("GET status = %d, want 503", resp.StatusCode)
	}
	if code := putAnnotations(t, ts.URL, mustJSON(t, []Annotation{bookmark("b")})); code != http.StatusServiceUnavailable {
		t.Errorf("PUT status = %d, want 503", code)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "{not json" {
		t.Errorf("file now %q, %v; want it untouched", data, err)
	}
}

func TestPDFHighlightRectsRoundTrip(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	h := highlight("p1")
	h.Location = "2"
	h.Rects = []Rect{{X: 0.1, Y: 0.2, W: 0.5, H: 0.03}, {X: 0.1, Y: 0.23, W: 0.9, H: 0.03}}
	if code := putAnnotations(t, ts.URL, mustJSON(t, []Annotation{h})); code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
	got := getAnnotations(t, ts.URL)
	if len(got) != 1 || len(got[0].Rects) != 2 || got[0].Rects[1] != h.Rects[1] {
		t.Errorf("got %+v, want the rects back", got)
	}
}
