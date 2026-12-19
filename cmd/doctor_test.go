package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/carloslimasis/grimoire/internal/config"
)

func TestCheckStatusTags(t *testing.T) {
	tests := []struct {
		status checkStatus
		want   string
	}{
		{statusOK, "[OK]  "},
		{statusFail, "[FAIL]"},
		{statusWarn, "[WARN]"},
		{statusSkip, "[SKIP]"},
		{checkStatus(99), "[??]  "},
	}
	for _, tt := range tests {
		if got := tt.status.tag(); got != tt.want {
			t.Errorf("status %d tag = %q, want %q", tt.status, got, tt.want)
		}
	}
}

func TestPadRight(t *testing.T) {
	if got := padRight("hi", 5); got != "hi   " {
		t.Errorf("padRight short = %q", got)
	}
	if got := padRight("exactly", 7); got != "exactly" {
		t.Errorf("padRight exact = %q", got)
	}
	if got := padRight("longer-than-width", 5); got != "longer-than-width" {
		t.Errorf("padRight long = %q (overflow must pass through unchanged)", got)
	}
}

func TestCheckHumbleBundle_notConfigured(t *testing.T) {
	got := checkHumbleBundle(context.Background(), config.HumbleCredentials{})
	if got.Status != statusSkip {
		t.Errorf("status = %v, want SKIP", got.Status)
	}
}

func TestCheckHumbleBundle_oldStyleCookie(t *testing.T) {
	// A bare value is the pre-Nov-2026 _simpleauth_sess shape: fail without
	// touching the network, and say what to paste instead.
	for _, cookie := range []string{"bare-value", "MTc5NzY4abc=", "_simpleauth_sess=x"} {
		got := checkHumbleBundle(context.Background(), config.HumbleCredentials{SessionCookie: cookie})
		if got.Status != statusFail || !strings.Contains(got.Message, "ory_session_") {
			t.Errorf("%q: status=%v msg=%q, want FAIL pointing at ory_session_", cookie, got.Status, got.Message)
		}
	}
}

const hbTestCookie = "ory_session_abc=cookie"

func TestCheckHumbleBundle_libraryListed(t *testing.T) {
	withHB(t, 200, `0:{"bundleItems":[{"id":"AAA","title":"Some Bundle"}]}`+"\n")
	got := checkHumbleBundle(context.Background(), config.HumbleCredentials{SessionCookie: hbTestCookie})
	if got.Status != statusOK {
		t.Fatalf("status = %v (%q), want OK", got.Status, got.Message)
	}
}

func TestCheckHumbleBundle_guestPageIsExpired(t *testing.T) {
	// Humble answers a dead session with 200 and a guest payload.
	withHB(t, 200, `0:{"logged_in":false}`+"\n")
	got := checkHumbleBundle(context.Background(), config.HumbleCredentials{SessionCookie: hbTestCookie})
	if got.Status != statusFail || !strings.Contains(got.Message, "expired") {
		t.Errorf("status=%v msg=%q, want FAIL mentioning expiry", got.Status, got.Message)
	}
}

func TestCheckHumbleBundle_loginRedirectIsExpired(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login?goto=/home/library", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	repointHB(t, srv.URL)
	got := checkHumbleBundle(context.Background(), config.HumbleCredentials{SessionCookie: hbTestCookie})
	if got.Status != statusFail || !strings.Contains(got.Message, "expired") {
		t.Errorf("status=%v msg=%q, want FAIL mentioning expiry", got.Status, got.Message)
	}
}

func TestCheckHumbleBundle_401SurfacesActionable(t *testing.T) {
	withHB(t, 401, "unauthorized")
	got := checkHumbleBundle(context.Background(), config.HumbleCredentials{SessionCookie: hbTestCookie})
	if got.Status != statusFail || !strings.Contains(got.Message, "expired") {
		t.Errorf("status=%v msg=%q, want FAIL mentioning expiry", got.Status, got.Message)
	}
}

func TestCheckHumbleBundle_500(t *testing.T) {
	withHB(t, 500, "boom")
	got := checkHumbleBundle(context.Background(), config.HumbleCredentials{SessionCookie: hbTestCookie})
	if got.Status != statusFail || !strings.Contains(got.Message, "500") {
		t.Errorf("status=%v msg=%q, want FAIL mentioning 500", got.Status, got.Message)
	}
}

func TestCheckHumbleBundle_sendsCookieAndRSC(t *testing.T) {
	var cookie, rsc string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, rsc = r.Header.Get("Cookie"), r.Header.Get("RSC")
		_, _ = w.Write([]byte(`0:{"bundleItems":[]}` + "\n"))
	}))
	t.Cleanup(srv.Close)
	repointHB(t, srv.URL)
	_ = checkHumbleBundle(context.Background(), config.HumbleCredentials{SessionCookie: hbTestCookie})
	if cookie != hbTestCookie {
		t.Errorf("server saw Cookie %q, want %q verbatim", cookie, hbTestCookie)
	}
	if rsc != "1" {
		t.Errorf("RSC header = %q, want 1 (asks Next.js for the flight payload)", rsc)
	}
}

// isolateConfigDir points config.Dir() at a fresh temp directory and returns
// it. It overrides every variable os.UserConfigDir() consults —
// $XDG_CONFIG_HOME (Linux), $HOME (macOS) and %APPDATA% (Windows) — so the
// doctor checks never see the developer's real credentials file.
func isolateConfigDir(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("APPDATA", tmp)
	dir := config.Dir()
	if !strings.HasPrefix(dir, tmp) {
		t.Fatalf("config.Dir() = %q escaped the temp dir %q", dir, tmp)
	}
	return dir
}

func TestCheckCredentialsFileMode_missing(t *testing.T) {
	isolateConfigDir(t)
	got := checkCredentialsFileMode()
	if runtime.GOOS == "windows" {
		if got.Status != statusSkip {
			t.Errorf("windows must skip, got %v", got.Status)
		}
		return
	}
	if got.Status != statusSkip {
		t.Errorf("status = %v, want SKIP for missing file", got.Status)
	}
}

func TestCheckCredentialsFileMode_correctPerm(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes are not meaningful on Windows")
	}
	subdir := isolateConfigDir(t)
	if err := os.MkdirAll(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subdir, "credentials.toml"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := checkCredentialsFileMode()
	if got.Status != statusOK {
		t.Errorf("status = %v, want OK; msg=%q", got.Status, got.Message)
	}
}

func TestCheckCredentialsFileMode_loosePermWarns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes are not meaningful on Windows")
	}
	subdir := isolateConfigDir(t)
	if err := os.MkdirAll(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subdir, "credentials.toml"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := checkCredentialsFileMode()
	if got.Status != statusWarn {
		t.Errorf("status = %v, want WARN for 0644 mode", got.Status)
	}
}

func TestCheckLeanpub_notConfigured(t *testing.T) {
	got := checkLeanpub(context.Background(), config.LeanpubCredentials{})
	if got.Status != statusSkip {
		t.Errorf("status = %v, want SKIP", got.Status)
	}
}

func TestCheckLeanpub_200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("library"))
	}))
	t.Cleanup(srv.Close)
	repointLeanpub(t, srv.URL+"/library")

	got := checkLeanpub(context.Background(), config.LeanpubCredentials{Cookie: "_session=abc"})
	if got.Status != statusOK {
		t.Errorf("status = %v (msg %q), want OK", got.Status, got.Message)
	}
}

func TestCheckLeanpub_redirectToSignInSurfacesActionable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/sign_in?redirectTo=%2Flibrary", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	repointLeanpub(t, srv.URL+"/library")

	got := checkLeanpub(context.Background(), config.LeanpubCredentials{Cookie: "_session=stale"})
	if got.Status != statusFail {
		t.Fatalf("status = %v, want FAIL", got.Status)
	}
	if !strings.Contains(got.Message, "expired") {
		t.Errorf("message %q should mention expiry", got.Message)
	}
}

// A valid cookie: Leanpub serves /library via a 302 to an authenticated
// location that is not /sign_in. The check must follow it to the 200, the same
// way the real sync does, rather than failing on the intermediate redirect.
func TestCheckLeanpub_followsAuthenticatedRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/library" {
			http.Redirect(w, r, "/library/dashboard", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("library"))
	}))
	t.Cleanup(srv.Close)
	repointLeanpub(t, srv.URL+"/library")

	got := checkLeanpub(context.Background(), config.LeanpubCredentials{Cookie: "_session=valid"})
	if got.Status != statusOK {
		t.Errorf("status = %v (msg %q), want OK", got.Status, got.Message)
	}
}

func TestCheckLeanpub_500(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	repointLeanpub(t, srv.URL+"/library")

	got := checkLeanpub(context.Background(), config.LeanpubCredentials{Cookie: "_session=abc"})
	if got.Status != statusFail || !strings.Contains(got.Message, "500") {
		t.Errorf("status=%v msg=%q, want FAIL mentioning 500", got.Status, got.Message)
	}
}

func TestCheckLeanpub_sendsCookies(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("_session"); err == nil {
			seen = c.Value
		}
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	repointLeanpub(t, srv.URL+"/library")

	_ = checkLeanpub(context.Background(), config.LeanpubCredentials{Cookie: "_session=the-cookie; csrf=x"})
	if seen != "the-cookie" {
		t.Errorf("server saw cookie %q, want the-cookie", seen)
	}
}

// repointLeanpub overrides the doctor's Leanpub URL for the duration of one
// test. Restored via t.Cleanup so parallel tests don't leak the override.
func repointLeanpub(t *testing.T, u string) {
	t.Helper()
	original := leanpubLibraryURL
	leanpubLibraryURL = u
	t.Cleanup(func() { leanpubLibraryURL = original })
}

func TestCheckChromium_noBrowserNeeded(t *testing.T) {
	creds := &config.Credentials{} // nothing configured
	got := checkChromium(creds)
	if got.Status != statusSkip {
		t.Errorf("status = %v, want SKIP when no browser-based platform is configured", got.Status)
	}
}

// --- helpers --------------------------------------------------------------

// withHB spins up an httptest server that always replies with code/body and
// repoints the doctor's HB URL vars to it for the duration of the test.
func withHB(t *testing.T, code int, body string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	repointHB(t, srv.URL)
}

// repointHB swaps the doctor's HB library URL so tests can inject any host.
func repointHB(t *testing.T, base string) {
	t.Helper()
	orig := hbLibraryURLDoctor
	hbLibraryURLDoctor = base + "/home/library"
	t.Cleanup(func() { hbLibraryURLDoctor = orig })
}
