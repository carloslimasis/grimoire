package config

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/carloslimasis/grimoire/internal/secret"
)

// memStore is an in-memory secret.Store with a programmable behaviour switch.
// Tests use it to drive Load/Save through every keychain interaction without
// touching the real OS keychain.
type memStore struct {
	data        map[string]string
	unavailable bool // when true, Set returns ErrUnavailable; Get/Delete miss silently
}

func newMemStore() *memStore { return &memStore{data: map[string]string{}} }

func (m *memStore) Get(account string) (string, error) {
	if m.unavailable {
		return "", secret.ErrUnavailable
	}
	v, ok := m.data[account]
	if !ok {
		return "", secret.ErrNotFound
	}
	return v, nil
}

func (m *memStore) Set(account, value string) error {
	if m.unavailable {
		return secret.ErrUnavailable
	}
	m.data[account] = value
	return nil
}

func (m *memStore) Delete(account string) error {
	delete(m.data, account)
	return nil
}

// withStore replaces the package-level secretStore for the duration of a test.
func withStore(t *testing.T, s secret.Store) {
	t.Helper()
	original := secretStore
	secretStore = s
	t.Cleanup(func() { secretStore = original })
}

// withConfigDir redirects Dir() into a temp directory and returns it. It
// overrides every variable os.UserConfigDir() consults — $XDG_CONFIG_HOME
// (Linux), $HOME (macOS: ~/Library/Application Support) and %APPDATA%
// (Windows) — and returns Dir() itself rather than assuming the Linux layout,
// so the tests never read or write the developer's real config on any OS.
func withConfigDir(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("APPDATA", tmp)
	dir := Dir()
	if !strings.HasPrefix(dir, tmp) {
		t.Fatalf("Dir() = %q escaped the temp dir %q", dir, tmp)
	}
	return dir
}

func TestSaveCredentials_secretsGoToKeychainNotFile(t *testing.T) {
	dir := withConfigDir(t)
	store := newMemStore()
	withStore(t, store)

	in := &Credentials{
		Manning:      PlatformCredentials{Email: "alice@example.com", Password: "manning-pw"},
		Pragprog:     PlatformCredentials{Email: "bob@example.com", Password: "pragprog-pw"},
		CasaDoCodigo: CasaDoCodigoCredentials{Email: "carol@example.com", OrderNumber: "ORDER-42"},
		HumbleBundle: HumbleCredentials{SessionCookie: "sess-cookie"},
	}

	fallback, err := SaveCredentials(in)
	if err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}
	if len(fallback) != 0 {
		t.Errorf("expected no fallbacks with healthy keychain, got %v", fallback)
	}

	// Every secret value must be in the in-memory store.
	wantKeychain := map[string]string{
		"manning.password":             "manning-pw",
		"pragprog.password":            "pragprog-pw",
		"casa_do_codigo.order_number":  "ORDER-42",
		"humble_bundle.session_cookie": "sess-cookie",
	}
	for k, v := range wantKeychain {
		if got := store.data[k]; got != v {
			t.Errorf("keychain[%q] = %q, want %q", k, got, v)
		}
	}

	// The on-disk credentials.toml must NOT contain the secrets.
	path := filepath.Join(dir, "credentials.toml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading credentials.toml: %v", err)
	}
	for _, secretVal := range []string{"manning-pw", "pragprog-pw", "ORDER-42", "sess-cookie"} {
		if strings.Contains(string(raw), secretVal) {
			t.Errorf("credentials.toml leaked secret %q:\n%s", secretVal, raw)
		}
	}
	// But the non-sensitive fields must be there.
	for _, public := range []string{"alice@example.com", "bob@example.com", "carol@example.com"} {
		if !strings.Contains(string(raw), public) {
			t.Errorf("credentials.toml missing non-secret %q:\n%s", public, raw)
		}
	}

	// File must be mode 0600 — credentials never on a world-readable file.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("credentials.toml mode = %v, want 0600", perm)
	}
}

func TestSaveCredentials_fallbackWhenKeychainUnavailable(t *testing.T) {
	dir := withConfigDir(t)
	store := newMemStore()
	store.unavailable = true
	withStore(t, store)

	in := &Credentials{
		Manning:      PlatformCredentials{Email: "a@x", Password: "pw-m"},
		HumbleBundle: HumbleCredentials{SessionCookie: "ck"},
	}
	fallback, err := SaveCredentials(in)
	if err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}
	sort.Strings(fallback)
	want := []string{"humble_bundle.session_cookie", "manning.password"}
	if !equal(fallback, want) {
		t.Errorf("fallback = %v, want %v", fallback, want)
	}

	// File must now contain the secrets, since the keychain refused them.
	raw, err := os.ReadFile(filepath.Join(dir, "credentials.toml"))
	if err != nil {
		t.Fatalf("reading credentials.toml: %v", err)
	}
	for _, v := range []string{"pw-m", "ck"} {
		if !strings.Contains(string(raw), v) {
			t.Errorf("expected secret %q in fallback file, got:\n%s", v, raw)
		}
	}
}

func TestSaveCredentials_clearsStaleKeychainEntriesForEmptyFields(t *testing.T) {
	withConfigDir(t)
	store := newMemStore()
	store.data["manning.password"] = "stale-value"
	store.data["pragprog.password"] = "keep-me"
	withStore(t, store)

	in := &Credentials{
		Manning:  PlatformCredentials{Email: "a@x", Password: ""}, // cleared
		Pragprog: PlatformCredentials{Email: "b@x", Password: "keep-me"},
	}
	if _, err := SaveCredentials(in); err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}

	if _, ok := store.data["manning.password"]; ok {
		t.Errorf("manning.password should have been deleted from keychain")
	}
	if store.data["pragprog.password"] != "keep-me" {
		t.Errorf("pragprog.password should still be set, got %q", store.data["pragprog.password"])
	}
}

func TestLoadCredentials_keychainOverridesFile(t *testing.T) {
	dir := withConfigDir(t)
	store := newMemStore()
	store.data["manning.password"] = "from-keychain"
	withStore(t, store)

	// Write a credentials.toml where the password is a legacy plaintext value.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tomlBody := `
[manning]
email = "a@x"
password = "from-file"
`
	if err := os.WriteFile(filepath.Join(dir, "credentials.toml"), []byte(tomlBody), 0o600); err != nil {
		t.Fatal(err)
	}

	creds, err := LoadCredentials()
	if err != nil {
		t.Fatalf("LoadCredentials: %v", err)
	}
	if creds.Manning.Email != "a@x" {
		t.Errorf("email = %q, want a@x", creds.Manning.Email)
	}
	if creds.Manning.Password != "from-keychain" {
		t.Errorf("password = %q, want from-keychain (keychain must override file)", creds.Manning.Password)
	}
}

func TestLoadCredentials_fileFallbackWhenKeychainEmpty(t *testing.T) {
	dir := withConfigDir(t)
	withStore(t, newMemStore()) // keychain has nothing

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tomlBody := `
[manning]
email = "a@x"
password = "legacy-plaintext"
[humble_bundle]
# order_keys is a leftover from the pre-Nov-2026 Humble site; it must be
# ignored, not rejected.
order_keys = ["k1", "k2"]
session_cookie = "legacy-cookie"
`
	if err := os.WriteFile(filepath.Join(dir, "credentials.toml"), []byte(tomlBody), 0o600); err != nil {
		t.Fatal(err)
	}

	creds, err := LoadCredentials()
	if err != nil {
		t.Fatalf("LoadCredentials: %v", err)
	}
	if creds.Manning.Password != "legacy-plaintext" {
		t.Errorf("password fallback failed, got %q", creds.Manning.Password)
	}
	if creds.HumbleBundle.SessionCookie != "legacy-cookie" {
		t.Errorf("cookie fallback failed, got %q", creds.HumbleBundle.SessionCookie)
	}
}

func TestLoadCredentials_keychainUnavailableLeavesFileValues(t *testing.T) {
	dir := withConfigDir(t)
	store := newMemStore()
	store.unavailable = true
	withStore(t, store)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tomlBody := `
[manning]
email = "a@x"
password = "from-file"
`
	if err := os.WriteFile(filepath.Join(dir, "credentials.toml"), []byte(tomlBody), 0o600); err != nil {
		t.Fatal(err)
	}

	creds, err := LoadCredentials()
	if err != nil {
		t.Fatalf("LoadCredentials: %v", err)
	}
	if creds.Manning.Password != "from-file" {
		t.Errorf("password = %q, want from-file (ErrUnavailable must not wipe file values)", creds.Manning.Password)
	}
}

func TestLoadCredentials_missingFileReturnsEmpty(t *testing.T) {
	withConfigDir(t)
	withStore(t, newMemStore())

	creds, err := LoadCredentials()
	if err != nil {
		t.Fatalf("LoadCredentials should not fail when file is missing: %v", err)
	}
	if creds == nil {
		t.Fatal("creds must not be nil")
	}
	if creds.Manning.Email != "" {
		t.Errorf("expected empty creds, got %+v", creds)
	}
}

func TestSaveCredentials_keychainSetError(t *testing.T) {
	withConfigDir(t)
	// A store that returns a non-ErrUnavailable error must surface as a wrapped error.
	withStore(t, &erroringStore{err: errors.New("boom")})

	_, err := SaveCredentials(&Credentials{
		Manning: PlatformCredentials{Email: "a@x", Password: "pw"},
	})
	if err == nil {
		t.Fatal("expected error from SaveCredentials")
	}
	if !strings.Contains(err.Error(), "manning.password") {
		t.Errorf("error %q should name the offending account", err)
	}
}

type erroringStore struct{ err error }

func (e *erroringStore) Get(string) (string, error) { return "", e.err }
func (e *erroringStore) Set(string, string) error   { return e.err }
func (e *erroringStore) Delete(string) error        { return nil }

func TestRoundTrip_saveThenLoad(t *testing.T) {
	withConfigDir(t)
	store := newMemStore()
	withStore(t, store)

	in := &Credentials{
		Manning:      PlatformCredentials{Email: "a@x", Password: "m-pw"},
		Pragprog:     PlatformCredentials{Email: "b@x", Password: "p-pw"},
		CasaDoCodigo: CasaDoCodigoCredentials{Email: "c@x", OrderNumber: "OR-1"},
		HumbleBundle: HumbleCredentials{SessionCookie: "sc"},
	}
	if _, err := SaveCredentials(in); err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}
	out, err := LoadCredentials()
	if err != nil {
		t.Fatalf("LoadCredentials: %v", err)
	}
	if out.Manning != in.Manning {
		t.Errorf("Manning roundtrip: got %+v, want %+v", out.Manning, in.Manning)
	}
	if out.Pragprog != in.Pragprog {
		t.Errorf("Pragprog roundtrip: got %+v, want %+v", out.Pragprog, in.Pragprog)
	}
	if out.CasaDoCodigo != in.CasaDoCodigo {
		t.Errorf("CasaDoCodigo roundtrip: got %+v, want %+v", out.CasaDoCodigo, in.CasaDoCodigo)
	}
	if out.HumbleBundle != in.HumbleBundle {
		t.Errorf("HumbleBundle roundtrip: got %+v, want %+v", out.HumbleBundle, in.HumbleBundle)
	}
}

func TestLoad_defaultsWhenNoConfigFile(t *testing.T) {
	withConfigDir(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !equal(cfg.Formats, []string{"epub", "pdf"}) {
		t.Errorf("default formats = %v, want [epub pdf]", cfg.Formats)
	}
	if cfg.DelayBetweenRequests != 2 {
		t.Errorf("default delay = %d, want 2", cfg.DelayBetweenRequests)
	}
	if !cfg.EditionDetection {
		t.Error("edition detection is off by default, want on")
	}
}

func TestLoad_editionDetectionCanBeTurnedOff(t *testing.T) {
	dir := withConfigDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]bool{
		"edition_detection = false\n":          false,
		"delay_between_requests_seconds = 3\n": true, // a file that doesn't mention it keeps the default
	} {
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.EditionDetection != want {
			t.Errorf("%q: edition detection = %v, want %v", body, cfg.EditionDetection, want)
		}
	}
}

func TestLoad_readsExistingFile(t *testing.T) {
	dir := withConfigDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `
formats = ["mobi", "epub"]
library_dir = "/tmp/books"
delay_between_requests_seconds = 7
`
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !equal(cfg.Formats, []string{"mobi", "epub"}) {
		t.Errorf("formats = %v", cfg.Formats)
	}
	if cfg.LibraryDir != "/tmp/books" {
		t.Errorf("library_dir = %q", cfg.LibraryDir)
	}
	if cfg.DelayBetweenRequests != 7 {
		t.Errorf("delay = %d", cfg.DelayBetweenRequests)
	}
}

// TestSaveCredentials_fileIsValidTOML belt-and-braces guard: the file we write
// must decode back into a Credentials, otherwise an unlucky encoder change
// could silently corrupt the on-disk format.
func TestSaveCredentials_fileIsValidTOML(t *testing.T) {
	dir := withConfigDir(t)
	withStore(t, newMemStore())
	in := &Credentials{
		Manning: PlatformCredentials{Email: "a@x", Password: "pw"},
	}
	if _, err := SaveCredentials(in); err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}
	var got Credentials
	if _, err := toml.DecodeFile(filepath.Join(dir, "credentials.toml"), &got); err != nil {
		t.Fatalf("decoding written file: %v", err)
	}
	if got.Manning.Email != "a@x" {
		t.Errorf("round-trip lost email: %+v", got)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
