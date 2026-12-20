package reader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func putFinished(t *testing.T, url, id, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+"/api/books/finished/"+id, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func listBooks(t *testing.T, url string) map[string]BookWithProgress {
	t.Helper()
	resp, err := http.Get(url + "/api/books")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list []BookWithProgress
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	out := map[string]BookWithProgress{}
	for _, b := range list {
		out[b.ID] = b
	}
	return out
}

// Finished belongs to the Book: marking one file finishes every format of
// it, and the mark survives a restart (ADR-0009).
func TestFinishedBelongsToTheBook(t *testing.T) {
	srv, libraryDir, configDir := newTestServer(t)
	mustWriteFile(t, filepath.Join(libraryDir, "manning", "Real_Book.pdf"), "%PDF-1.4")
	if err := srv.rescan(); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	if code := putFinished(t, ts.URL, "manning/Real_Book.epub", `{"finished": true}`); code != http.StatusNoContent {
		t.Fatalf("PUT = %d", code)
	}
	books := listBooks(t, ts.URL)
	epub, pdf := books["manning/Real_Book.epub"], books["manning/Real_Book.pdf"]
	if epub.Finished == "" || pdf.Finished != epub.Finished {
		t.Errorf("finished: epub %q, pdf %q; want the same, set", epub.Finished, pdf.Finished)
	}

	srv2, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	if got := listBooks(t, ts2.URL)["manning/Real_Book.pdf"].Finished; got != epub.Finished {
		t.Errorf("after restart finished = %q, want %q", got, epub.Finished)
	}

	if code := putFinished(t, ts2.URL, "manning/Real_Book.pdf", `{"finished": false}`); code != http.StatusNoContent {
		t.Fatalf("PUT unmark = %d", code)
	}
	if got := listBooks(t, ts2.URL)["manning/Real_Book.epub"].Finished; got != "" {
		t.Errorf("after unmarking finished = %q", got)
	}
}

func TestMarkingFinishedAgainKeepsTheDate(t *testing.T) {
	srv, _, _ := newTestServer(t)
	srv.progress.Finished["manning/Real_Book"] = "2026-01-02T03:04:05Z"
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	putFinished(t, ts.URL, "manning/Real_Book.epub", `{"finished": true}`)
	if got := listBooks(t, ts.URL)["manning/Real_Book.epub"].Finished; got != "2026-01-02T03:04:05Z" {
		t.Errorf("finished = %q, want the original date", got)
	}
}

func TestPutFinishedRejectsBadRequests(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	for _, body := range []string{"", "{}", `{"finished": "yes"}`, "nope"} {
		if code := putFinished(t, ts.URL, "manning/Real_Book.epub", body); code != http.StatusBadRequest {
			t.Errorf("body %q: status = %d, want 400", body, code)
		}
	}
	if code := putFinished(t, ts.URL, "manning/Nope.epub", `{"finished": true}`); code != http.StatusNotFound {
		t.Errorf("unknown book: status = %d, want 404", code)
	}
}

func TestFinishedReachesTheNotebook(t *testing.T) {
	ts, vault := vaultServer(t)
	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1")}))
	path := filepath.Join(vault, "Real Book.md")

	putFinished(t, ts.URL, "manning/Real_Book.epub", `{"finished": true}`)
	if got := readFile(t, path); !strings.Contains(got, "\nfinished: 20") {
		t.Errorf("Notebook lacks the finished date:\n%s", got)
	}
	putFinished(t, ts.URL, "manning/Real_Book.epub", `{"finished": false}`)
	if got := readFile(t, path); strings.Contains(got, "finished:") {
		t.Errorf("unmarking left the finished key:\n%s", got)
	}
}
