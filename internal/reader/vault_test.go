package reader

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func putVault(t *testing.T, url, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+"/api/settings/vault", strings.NewReader(body))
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

func getNotebook(t *testing.T, url string) notebookView {
	t.Helper()
	resp, err := http.Get(url + "/api/books/notebook/manning/Real_Book.epub")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET notebook status = %d", resp.StatusCode)
	}
	var v notebookView
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// vaultServer is a test server with a Vault Folder set.
func vaultServer(t *testing.T) (ts *httptest.Server, vault string) {
	t.Helper()
	srv, _, _ := newTestServer(t)
	ts = httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	vault = t.TempDir()
	if code := putVault(t, ts.URL, mustJSON(t, map[string]string{"vault_dir": vault})); code != http.StatusNoContent {
		t.Fatalf("PUT vault = %d", code)
	}
	return ts, vault
}

func TestNotebookWrittenOnSave(t *testing.T) {
	ts, vault := vaultServer(t)
	if _, err := os.Stat(filepath.Join(vault, "Real Book.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a Notebook was written before there was anything to say")
	}

	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{bookmark("b1")}))
	if _, err := os.Stat(filepath.Join(vault, "Real Book.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("bookmarks alone wrote a Notebook")
	}

	if code := putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1"), bookmark("b1")})); code != http.StatusNoContent {
		t.Fatalf("PUT = %d", code)
	}
	got := readFile(t, filepath.Join(vault, "Real Book.md"))
	for _, want := range []string{`grimoire_book: "manning/Real_Book"`, "## Chapter One", "> a passage", "^h1", "why it matters"} {
		if !strings.Contains(got, want) {
			t.Errorf("Notebook lacks %q:\n%s", want, got)
		}
	}
	if v := getNotebook(t, ts.URL); v.Vault.Path != "Real Book.md" || v.Vault.Error != "" || v.Vault.Dir != vault {
		t.Errorf("status = %+v", v.Vault)
	}

	// Deleting every highlight empties the region but keeps the file.
	putAnnotations(t, ts.URL, "[]")
	got = readFile(t, filepath.Join(vault, "Real Book.md"))
	if strings.Contains(got, "a passage") || !strings.Contains(got, notebookEnd) {
		t.Errorf("after deleting everything:\n%s", got)
	}
}

func TestNotebookFoundAfterMoveAndUserTextKept(t *testing.T) {
	ts, vault := vaultServer(t)
	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1")}))

	moved := filepath.Join(vault, "Books", "Renamed.md")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	content := readFile(t, filepath.Join(vault, "Real Book.md")) + "\nMy own words.\n"
	if err := os.WriteFile(moved, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(vault, "Real Book.md")); err != nil {
		t.Fatal(err)
	}

	second := highlight("h2")
	second.Text = "another passage"
	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1"), second}))
	got := readFile(t, moved)
	if !strings.Contains(got, "another passage") || !strings.Contains(got, "My own words.") {
		t.Errorf("moved Notebook:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(vault, "Real Book.md")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a second Notebook was created instead of updating the moved one")
	}
	if v := getNotebook(t, ts.URL); v.Vault.Path != filepath.Join("Books", "Renamed.md") {
		t.Errorf("path = %q", v.Vault.Path)
	}
}

func TestNotebookNeverTouchesTheUsersOwnFile(t *testing.T) {
	ts, vault := vaultServer(t)
	mine := filepath.Join(vault, "Real Book.md")
	mustWriteFile(t, mine, "my own note about this book\n")

	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1")}))
	if got := readFile(t, mine); got != "my own note about this book\n" {
		t.Errorf("the user's file was changed:\n%s", got)
	}
	if got := readFile(t, filepath.Join(vault, "Real Book (Manning).md")); !strings.Contains(got, "a passage") {
		t.Errorf("Notebook under the suffixed name:\n%s", got)
	}
}

func TestBrokenMarkersFailTheNotebookNotTheSave(t *testing.T) {
	ts, vault := vaultServer(t)
	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1")}))
	path := filepath.Join(vault, "Real Book.md")
	broken := strings.Replace(readFile(t, path), notebookEnd, "", 1)
	mustWriteFile(t, path, broken)

	if code := putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1"), highlight("h2")})); code != http.StatusNoContent {
		t.Fatalf("the save failed with %d because of the Notebook", code)
	}
	if got := getAnnotations(t, ts.URL); len(got) != 2 {
		t.Errorf("annotations = %d, want 2", len(got))
	}
	if readFile(t, path) != broken {
		t.Error("a Notebook with broken markers was rewritten")
	}
	if v := getNotebook(t, ts.URL); !strings.Contains(v.Vault.Error, "markers") {
		t.Errorf("status error = %q", v.Vault.Error)
	}
}

func TestSyncNotebooksAtStartup(t *testing.T) {
	srv, libraryDir, configDir := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1")}))
	ts.Close()

	vault := t.TempDir()
	settings := DefaultSettings()
	settings.VaultDir = vault
	if err := saveSettings(configDir, settings); err != nil {
		t.Fatal(err)
	}
	srv2, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	srv2.SyncNotebooks()
	if got := readFile(t, filepath.Join(vault, "Real Book.md")); !strings.Contains(got, "a passage") {
		t.Errorf("startup sync:\n%s", got)
	}
}

func TestNotebookMarkdownWithoutVault(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	putAnnotations(t, ts.URL, mustJSON(t, []Annotation{highlight("h1"), bookmark("b1")}))
	v := getNotebook(t, ts.URL)
	if v.Filename != "Real Book.md" || v.Vault.Dir != "" || v.Vault.CanPick {
		t.Errorf("view = %+v", v)
	}
	if !strings.Contains(v.Markdown, "> a passage") || !strings.Contains(v.Markdown, notebookStart) {
		t.Errorf("markdown:\n%s", v.Markdown)
	}
}

func TestPutVaultValidates(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	file := filepath.Join(t.TempDir(), "a-file")
	mustWriteFile(t, file, "x")
	for _, body := range []string{
		`{}`,
		`{"vault_dir": "relative/path"}`,
		mustJSON(t, map[string]string{"vault_dir": file}),
		mustJSON(t, map[string]string{"vault_dir": filepath.Join(t.TempDir(), "missing")}),
		`{"vault_dir": "/tmp", "extra": 1}`,
	} {
		if code := putVault(t, ts.URL, body); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", body, code)
		}
	}
	if code := putVault(t, ts.URL, `{"vault_dir": ""}`); code != http.StatusNoContent {
		t.Errorf("turning Notebooks off: status = %d", code)
	}
}

func TestPickVault(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	resp, err := http.Post(ts.URL+"/api/settings/vault/pick", "", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("without a chooser: status = %d, want 501", resp.StatusCode)
	}

	srv.PickFolder = func() (string, error) { return "/Users/me/Vault", nil }
	resp, err = http.Post(ts.URL+"/api/settings/vault/pick", "", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body["path"] != "/Users/me/Vault" {
		t.Errorf("body = %v, err = %v", body, err)
	}
}
