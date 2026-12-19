package reader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSettingsDefaultWhenNothingSaved(t *testing.T) {
	srv, _, _ := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	if got := getSettings(t, ts.URL); got != DefaultSettings() {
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
	if got := getSettings(t, ts.URL); got != DefaultSettings() {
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
			if err != nil || got != DefaultSettings() {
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
	if got != want {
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
