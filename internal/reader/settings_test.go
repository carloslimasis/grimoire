package reader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func getSettings(t *testing.T, url string) Settings {
	t.Helper()
	resp, err := http.Get(url + "/api/settings")
	if err != nil {
		t.Fatalf("GET /api/settings: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var s Settings
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	return s
}

func putSettings(t *testing.T, url, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+"/api/settings", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT /api/settings: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func settingsJSON(t *testing.T, mutate func(*Typography)) string {
	t.Helper()
	s := DefaultSettings()
	mutate(&s.Typography)
	data, err := json.Marshal(map[string]Typography{"typography": s.Typography})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSettingsDefaultWhenNothingSaved(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	if got := getSettings(t, ts.URL); !reflect.DeepEqual(got, DefaultSettings()) {
		t.Errorf("got %+v, want the defaults", got)
	}
}

func TestSettingsPersistAcrossRestart(t *testing.T) {
	srv, libraryDir, configDir := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	body := settingsJSON(t, func(ty *Typography) {
		ty.Font = "sans"
		ty.FontSize = 130
		ty.Theme = "sepia"
		ty.Flow = "scrolled"
	})
	if code := putSettings(t, ts.URL, body); code != http.StatusNoContent {
		t.Fatalf("PUT status = %d, want 204", code)
	}
	ts.Close()

	srv2, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	got := getSettings(t, ts2.URL).Typography
	if got.Font != "sans" || got.FontSize != 130 || got.Theme != "sepia" || got.Flow != "scrolled" {
		t.Errorf("after restart got %+v, want the saved settings", got)
	}
}

func TestPutSettingsRejectsInvalid(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	cases := map[string]string{
		"unknown font":     settingsJSON(t, func(ty *Typography) { ty.Font = "comic" }),
		"font too small":   settingsJSON(t, func(ty *Typography) { ty.FontSize = 10 }),
		"line height huge": settingsJSON(t, func(ty *Typography) { ty.LineHeight = 9 }),
		"unknown theme":    settingsJSON(t, func(ty *Typography) { ty.Theme = "neon" }),
		"unknown flow":     settingsJSON(t, func(ty *Typography) { ty.Flow = "sideways" }),
		"unknown field":    `{"typography":{},"extra":1}`,
		"not json":         `nope`,
		"empty typography": `{"typography":{}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if code := putSettings(t, ts.URL, body); code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", code)
			}
		})
	}
	if got := getSettings(t, ts.URL); !reflect.DeepEqual(got, DefaultSettings()) {
		t.Errorf("rejected PUTs changed the settings to %+v", got)
	}
}

func TestLoadSettingsFallsBackToDefaults(t *testing.T) {
	cases := map[string]string{
		"corrupt":       `{not json`,
		"invalid value": `{"typography":{"font":"comic"}}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			mustWriteFile(t, filepath.Join(dir, settingsFileName), content)
			got, err := loadSettings(dir)
			if err != nil || !reflect.DeepEqual(got, DefaultSettings()) {
				t.Errorf("got %+v, %v; want defaults and no error", got, err)
			}
		})
	}
}

func TestLoadSettingsKeepsDefaultsForMissingFields(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, filepath.Join(dir, settingsFileName), `{"typography":{"font_size":120}}`)
	got, err := loadSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultSettings()
	want.Typography.FontSize = 120
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want defaults with font_size 120", got)
	}
}

func TestSaveSettingsWritesPrivateFile(t *testing.T) {
	dir := t.TempDir()
	if err := saveSettings(dir, DefaultSettings()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, settingsFileName))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("mode = %v, want no group/other access", info.Mode().Perm())
	}
}

func putPDFView(t *testing.T, url, id, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+"/api/settings/pdf/"+id, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT pdf view: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func newPDFTestServer(t *testing.T) (ts *httptest.Server, libraryDir, configDir string) {
	t.Helper()
	libraryDir, configDir = t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(libraryDir, "leanpub", "Ledger.pdf"), "pdf-bytes")
	mustWriteFile(t, filepath.Join(libraryDir, "manning", "Real_Book.epub"), "epub-bytes")
	srv, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts = httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, libraryDir, configDir
}

func TestPDFViewIsSavedPerBookAndSurvivesTypographyChanges(t *testing.T) {
	ts, libraryDir, configDir := newPDFTestServer(t)

	if code := putPDFView(t, ts.URL, "leanpub/Ledger.pdf", `{"fit":"custom","scale":1.5,"layout":"scroll"}`); code != http.StatusNoContent {
		t.Fatalf("PUT pdf view status = %d, want 204", code)
	}
	// Changing the typography afterwards must not drop it.
	if code := putSettings(t, ts.URL, settingsJSON(t, func(ty *Typography) { ty.FontSize = 120 })); code != http.StatusNoContent {
		t.Fatalf("PUT settings status = %d, want 204", code)
	}

	srv2, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	got := getSettings(t, ts2.URL)
	want := PDFView{Fit: "custom", Scale: 1.5, Layout: "scroll"}
	if got.PDF["leanpub/Ledger.pdf"] != want || got.Typography.FontSize != 120 {
		t.Errorf("after restart got %+v, want the PDF view and font size 120", got)
	}
}

func TestPutPDFViewRejects(t *testing.T) {
	ts, _, _ := newPDFTestServer(t)
	cases := []struct {
		name, id, body string
		want           int
	}{
		{"unknown book", "leanpub/Nope.pdf", `{"fit":"width","scale":1,"layout":"paged"}`, http.StatusNotFound},
		{"not a PDF", "manning/Real_Book.epub", `{"fit":"width","scale":1,"layout":"paged"}`, http.StatusNotFound},
		{"unknown fit", "leanpub/Ledger.pdf", `{"fit":"stretch","scale":1,"layout":"paged"}`, http.StatusBadRequest},
		{"scale too big", "leanpub/Ledger.pdf", `{"fit":"custom","scale":40,"layout":"paged"}`, http.StatusBadRequest},
		{"unknown layout", "leanpub/Ledger.pdf", `{"fit":"page","scale":1,"layout":"spiral"}`, http.StatusBadRequest},
		{"unknown field", "leanpub/Ledger.pdf", `{"fit":"page","scale":1,"layout":"paged","x":1}`, http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if code := putPDFView(t, ts.URL, c.id, c.body); code != c.want {
				t.Errorf("status = %d, want %d", code, c.want)
			}
		})
	}
}

func TestPutSettingsDoesNotAcceptPDFViews(t *testing.T) {
	ts, _, _ := newPDFTestServer(t)
	body := strings.TrimSuffix(settingsJSON(t, func(*Typography) {}), "}") +
		`,"pdf":{"leanpub/Ledger.pdf":{"fit":"page","scale":1,"layout":"paged"}}}`
	if code := putSettings(t, ts.URL, body); code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (PDF views have their own route)", code)
	}
}

func TestLoadSettingsDropsOnlyInvalidPDFViews(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, filepath.Join(dir, settingsFileName), `{
  "typography": {"font_size": 110},
  "pdf": {
    "a/good.pdf": {"fit": "page", "scale": 1, "layout": "scroll"},
    "a/bad.pdf": {"fit": "stretch", "scale": 1, "layout": "paged"}
  }
}`)
	got, err := loadSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.PDF["a/bad.pdf"]; ok {
		t.Error("kept an invalid PDF view")
	}
	if got.PDF["a/good.pdf"].Layout != "scroll" || got.Typography.FontSize != 110 {
		t.Errorf("got %+v, want the valid view and the typography kept", got)
	}
}

func putLanguage(t *testing.T, url, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+"/api/settings/language", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT /api/settings/language: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestLanguageIsSavedAndSurvivesTypographyChanges(t *testing.T) {
	srv, libraryDir, configDir := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())

	if got := getSettings(t, ts.URL).Language; got != "auto" {
		t.Fatalf("default language = %q, want auto", got)
	}
	if code := putLanguage(t, ts.URL, `{"language":"pt-BR"}`); code != http.StatusNoContent {
		t.Fatalf("PUT language status = %d, want 204", code)
	}
	// Changing the typography afterwards must not reset it.
	if code := putSettings(t, ts.URL, settingsJSON(t, func(ty *Typography) { ty.FontSize = 120 })); code != http.StatusNoContent {
		t.Fatalf("PUT settings status = %d, want 204", code)
	}
	ts.Close()

	srv2, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	got := getSettings(t, ts2.URL)
	if got.Language != "pt-BR" || got.Typography.FontSize != 120 {
		t.Errorf("after restart got language %q, font size %d; want pt-BR and 120", got.Language, got.Typography.FontSize)
	}
}

func TestPutLanguageRejectsInvalid(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	cases := map[string]string{
		"unsupported language": `{"language":"de"}`,
		"region not offered":   `{"language":"pt-PT"}`,
		"empty":                `{"language":""}`,
		"missing":              `{}`,
		"unknown field":        `{"language":"en","extra":1}`,
		"not json":             `nope`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if code := putLanguage(t, ts.URL, body); code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", code)
			}
		})
	}
	if got := getSettings(t, ts.URL).Language; got != "auto" {
		t.Errorf("rejected PUTs changed the language to %q", got)
	}
}

func TestLoadSettingsResetsAnUnknownLanguage(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, filepath.Join(dir, settingsFileName), `{"typography": {"font_size": 110}, "language": "klingon"}`)
	got, err := loadSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Language != "auto" || got.Typography.FontSize != 110 {
		t.Errorf("got language %q, font size %d; want auto and the saved 110", got.Language, got.Typography.FontSize)
	}
}

func putShelf(t *testing.T, url, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url+"/api/settings/shelf", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT /api/settings/shelf: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestShelfViewIsSavedAndSurvivesARestart(t *testing.T) {
	srv, libraryDir, configDir := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	if got := getSettings(t, ts.URL).Shelf; got != (ShelfView{Sort: "recent", Group: "none"}) {
		t.Fatalf("default shelf view = %+v", got)
	}
	if code := putShelf(t, ts.URL, `{"sort":"author","group":"platform"}`); code != http.StatusNoContent {
		t.Fatalf("PUT shelf status = %d, want 204", code)
	}
	// Changing the typography afterwards must not reset it.
	putSettings(t, ts.URL, settingsJSON(t, func(ty *Typography) { ty.FontSize = 120 }))
	ts.Close()

	srv2, err := NewServer(libraryDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	if got := getSettings(t, ts2.URL).Shelf; got != (ShelfView{Sort: "author", Group: "platform"}) {
		t.Errorf("after restart shelf view = %+v", got)
	}
}

func TestPutShelfRejectsInvalid(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	for name, body := range map[string]string{
		"unknown sort":  `{"sort":"size","group":"none"}`,
		"unknown group": `{"sort":"title","group":"format"}`,
		"missing group": `{"sort":"title"}`,
		"unknown field": `{"sort":"title","group":"none","filter":"pdf"}`,
		"not json":      `nope`,
	} {
		t.Run(name, func(t *testing.T) {
			if code := putShelf(t, ts.URL, body); code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", code)
			}
		})
	}
}

func TestLoadSettingsResetsAnUnknownShelfView(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, filepath.Join(dir, settingsFileName), `{"shelf": {"sort": "mood", "group": "none"}}`)
	got, err := loadSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Shelf != DefaultSettings().Shelf {
		t.Errorf("shelf view = %+v, want the default", got.Shelf)
	}
}
