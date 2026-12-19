package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/platform/casadocodigo"
	"github.com/carloslimasis/grimoire/internal/platform/humblebundle"
	"github.com/carloslimasis/grimoire/internal/platform/manning"
	"github.com/carloslimasis/grimoire/internal/platform/pragprog"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var doctorDeep bool

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check that grimoire is healthy: credentials, auth, environment",
	Long: `Verify the configuration and the per-platform authentication non-destructively.
Default mode runs HTTP-only checks (fast). Use --deep to also boot the Rod
browser for Pragprog and Casa do Código (slow, ~10-20s extra).

Reports one line per check (` + "`nginx -t`" + ` style). Exit code is 0 when no
check is FAIL, 1 otherwise. WARN does not trigger a non-zero exit, so doctor
can be chained as ` + "`grimoire doctor && grimoire sync`" + `.`,
	// Suppress cobra's auto-printed "Error: …" — the FAIL lines already explain
	// what's wrong; cobra restating it would be noise.
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE:          runDoctor,
}

func init() {
	doctorCmd.Flags().BoolVar(&doctorDeep, "deep", false, "verify Pragprog and Casa do Código via the browser (slow)")
	rootCmd.AddCommand(doctorCmd)
}

// checkStatus is the result of one check: OK / WARN / FAIL / SKIP.
// SKIP is used when a check is intentionally not run (platform not configured,
// OS doesn't support the check). It does not contribute to the failure count.
type checkStatus int

const (
	statusOK checkStatus = iota
	statusWarn
	statusFail
	statusSkip
)

func (s checkStatus) tag() string {
	switch s {
	case statusOK:
		return "[OK]  "
	case statusFail:
		return "[FAIL]"
	case statusWarn:
		return "[WARN]"
	case statusSkip:
		return "[SKIP]"
	}
	return "[??]  "
}

type check struct {
	Category string
	Status   checkStatus
	Message  string
}

func runDoctor(_ *cobra.Command, _ []string) error {
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}

	// 60s upper bound covers --deep on a cold machine (Rod downloading Chromium,
	// slow network). Default mode finishes well under a second.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	results := []check{
		checkManning(creds.Manning),
	}
	if doctorDeep {
		results = append(results,
			checkPragprogDeep(ctx, creds.Pragprog),
			checkCasaDoCodigoDeep(creds.CasaDoCodigo),
		)
	} else {
		results = append(results,
			checkPragprogShallow(creds.Pragprog),
			checkCasaDoCodigoShallow(creds.CasaDoCodigo),
		)
	}
	results = append(results,
		checkHumbleBundle(ctx, creds.HumbleBundle),
		checkLeanpub(ctx, creds.Leanpub),
		checkChromium(creds),
		checkCredentialsFileMode(),
	)

	return renderDoctor(results)
}

// checkManning calls manning.New, which already performs the CAS login round
// trip. Success there means the credentials reach the dashboard.
func checkManning(c config.PlatformCredentials) check {
	if c.Email == "" || c.Password == "" {
		return check{Category: "manning", Status: statusSkip, Message: "not configured"}
	}
	if _, err := manning.New(c.Email, c.Password); err != nil {
		return check{Category: "manning", Status: statusFail, Message: err.Error()}
	}
	return check{Category: "manning", Status: statusOK, Message: "CAS login ok"}
}

func checkPragprogShallow(c config.PlatformCredentials) check {
	if c.Email == "" || c.Password == "" {
		return check{Category: "pragprog", Status: statusSkip, Message: "not configured"}
	}
	return check{Category: "pragprog", Status: statusOK, Message: "credentials present (run --deep to verify with browser)"}
}

func checkPragprogDeep(ctx context.Context, c config.PlatformCredentials) check {
	if c.Email == "" || c.Password == "" {
		return check{Category: "pragprog", Status: statusSkip, Message: "not configured"}
	}
	// pragprog.New runs the full launch-login-scrape-close pipeline; a successful
	// return means the browser auth chain works end-to-end.
	if _, err := pragprog.New(ctx, c.Email, c.Password); err != nil {
		return check{Category: "pragprog", Status: statusFail, Message: err.Error()}
	}
	return check{Category: "pragprog", Status: statusOK, Message: "browser login ok"}
}

func checkCasaDoCodigoShallow(c config.CasaDoCodigoCredentials) check {
	if c.Email == "" || c.OrderNumber == "" {
		return check{Category: "casa-do-codigo", Status: statusSkip, Message: "not configured"}
	}
	return check{Category: "casa-do-codigo", Status: statusOK, Message: "credentials present (run --deep to verify with browser)"}
}

func checkCasaDoCodigoDeep(c config.CasaDoCodigoCredentials) check {
	if c.Email == "" || c.OrderNumber == "" {
		return check{Category: "casa-do-codigo", Status: statusSkip, Message: "not configured"}
	}
	if _, err := casadocodigo.New(c.Email, c.OrderNumber); err != nil {
		return check{Category: "casa-do-codigo", Status: statusFail, Message: err.Error()}
	}
	return check{Category: "casa-do-codigo", Status: statusOK, Message: "browser login ok"}
}

// hbLibraryURLDoctor is inlined here rather than reused from the humblebundle
// package because doctor only needs one request (the library listing) and
// exporting a Ping helper would widen that package's API for one caller. The
// cookie's shape check is shared (humblebundle.CheckCookieShape). A
// var (not a const) so tests can repoint it at an httptest server.
var hbLibraryURLDoctor = "https://www.humblebundle.com/home/library"

// errHBLogin marks a redirect to Humble's login host: the session is gone.
var errHBLogin = errors.New("redirected to login")

// checkHumbleBundle asks /home/library for its flight payload (`RSC: 1`) with
// the session cookie. Humble never answers 401 for a dead session: it serves
// a guest page (no "bundleItems") or redirects to auth.humblebundle.com.
func checkHumbleBundle(ctx context.Context, c config.HumbleCredentials) check {
	const category = "humble-bundle"
	expired := check{Category: category, Status: statusFail, Message: "session cookie expired or invalid (refresh: see README → Humble Bundle)"}
	if c.SessionCookie == "" {
		return check{Category: category, Status: statusSkip, Message: "not configured"}
	}
	if err := humblebundle.CheckCookieShape(c.SessionCookie); err != nil {
		return check{Category: category, Status: statusFail, Message: err.Error()}
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if strings.HasPrefix(req.URL.Host, "auth.") || strings.Contains(req.URL.Path, "/login") {
				return errHBLogin
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hbLibraryURLDoctor, http.NoBody)
	if err != nil {
		return check{Category: category, Status: statusFail, Message: "building request: " + err.Error()}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36")
	req.Header.Set("RSC", "1")
	req.Header.Set("Accept", "text/x-component")
	req.Header.Set("Cookie", c.SessionCookie)

	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errHBLogin) {
			return expired
		}
		return check{Category: category, Status: statusFail, Message: "network error: " + err.Error()}
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			return check{Category: category, Status: statusFail, Message: "reading library: " + err.Error()}
		}
		if !strings.Contains(string(body), `"bundleItems"`) {
			return expired
		}
		return check{Category: category, Status: statusOK, Message: "session cookie ok (library listed)"}
	case http.StatusUnauthorized, http.StatusForbidden:
		return expired
	default:
		return check{Category: category, Status: statusFail, Message: fmt.Sprintf("unexpected status %d from library page", resp.StatusCode)}
	}
}

// leanpubLibraryURL is a var so doctor tests can repoint it at httptest.
var leanpubLibraryURL = "https://leanpub.com/library"

// errLeanpubSignIn mirrors the leanpub platform: a request bounced to /sign_in
// means the cookie is expired. We surface it through the redirect path so a
// valid cookie's intermediate redirects (Leanpub serves /library via a 302 to
// an authenticated location) are followed transparently, exactly as the real
// sync does.
var errLeanpubSignIn = errors.New("sign_in")

// checkLeanpub pings /library with the supplied cookie, following redirects the
// same way the platform does. A final 200 confirms the cookie still
// authenticates; a redirect to /sign_in means it has expired. Any other status
// is reported verbatim.
func checkLeanpub(ctx context.Context, c config.LeanpubCredentials) check {
	if c.Cookie == "" {
		return check{Category: "leanpub", Status: statusSkip, Message: "not configured"}
	}

	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(leanpubLibraryURL)
	for _, pair := range strings.Split(c.Cookie, ";") {
		pair = strings.TrimSpace(pair)
		eq := strings.Index(pair, "=")
		if eq < 1 {
			continue
		}
		jar.SetCookies(u, []*http.Cookie{{
			Name:  strings.TrimSpace(pair[:eq]),
			Value: strings.TrimSpace(pair[eq+1:]),
		}})
	}

	client := &http.Client{
		Jar:     jar,
		Timeout: 10 * time.Second,
		// Follow redirects (a valid cookie lands /library on an authenticated
		// 200 via one), but treat a /sign_in bounce as an expired cookie.
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if strings.Contains(req.URL.Path, "/sign_in") {
				return errLeanpubSignIn
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, leanpubLibraryURL, http.NoBody)
	if err != nil {
		return check{Category: "leanpub", Status: statusFail, Message: "building request: " + err.Error()}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errLeanpubSignIn) {
			return check{Category: "leanpub", Status: statusFail, Message: "cookie expired (refresh: see README → Leanpub)"}
		}
		return check{Category: "leanpub", Status: statusFail, Message: "network error: " + err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return check{Category: "leanpub", Status: statusOK, Message: "cookie ok (200)"}
	}
	return check{Category: "leanpub", Status: statusFail, Message: fmt.Sprintf("unexpected status %d", resp.StatusCode)}
}

// checkChromium reports whether Pragprog/CdC will have a browser to launch.
// Only fires when a browser-based platform is configured; otherwise this is
// SKIP since Chromium isn't needed at all.
func checkChromium(creds *config.Credentials) check {
	browserNeeded := (creds.Pragprog.Email != "" && creds.Pragprog.Password != "") ||
		(creds.CasaDoCodigo.Email != "" && creds.CasaDoCodigo.OrderNumber != "")
	if !browserNeeded {
		return check{Category: "environment", Status: statusSkip, Message: "no browser-based platforms configured, Chromium not needed"}
	}

	candidates := []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome"}
	switch runtime.GOOS {
	case "darwin":
		// LookPath won't find .app bundles; check the canonical install location.
		if _, err := os.Stat("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"); err == nil {
			return check{Category: "environment", Status: statusOK, Message: "Chrome found at /Applications/Google Chrome.app"}
		}
		if _, err := os.Stat("/Applications/Chromium.app/Contents/MacOS/Chromium"); err == nil {
			return check{Category: "environment", Status: statusOK, Message: "Chromium found at /Applications/Chromium.app"}
		}
	case "windows":
		candidates = append(candidates, "chrome.exe", "chromium.exe")
	}

	for _, name := range candidates {
		if _, err := exec.LookPath(name); err == nil {
			return check{Category: "environment", Status: statusOK, Message: "Chromium/Chrome found in $PATH (" + name + ")"}
		}
	}

	// Rod also caches a downloaded Chromium under ~/.cache/rod — treat that as OK.
	if home, err := os.UserHomeDir(); err == nil {
		entries, _ := os.ReadDir(filepath.Join(home, ".cache", "rod", "browser"))
		if len(entries) > 0 {
			return check{Category: "environment", Status: statusOK, Message: "Rod-managed Chromium present in ~/.cache/rod/browser"}
		}
	}

	return check{
		Category: "environment",
		Status:   statusWarn,
		Message:  "Chromium not found; Rod will auto-download (~150 MB) on first Pragprog/CdC sync",
	}
}

// checkCredentialsFileMode warns when credentials.toml is world-readable on
// platforms that have POSIX modes. On Windows, NTFS ACLs are the relevant
// model and `mode` bits don't carry the same meaning, so we skip.
func checkCredentialsFileMode() check {
	if runtime.GOOS == "windows" {
		return check{Category: "environment", Status: statusSkip, Message: "credentials.toml mode check skipped on Windows (NTFS ACLs)"}
	}
	path := filepath.Join(config.Dir(), "credentials.toml")
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return check{Category: "environment", Status: statusSkip, Message: "credentials.toml not found (run `grimoire config set-credentials`)"}
		}
		return check{Category: "environment", Status: statusFail, Message: "stat credentials.toml: " + err.Error()}
	}
	mode := info.Mode().Perm()
	if mode == 0o600 {
		return check{Category: "environment", Status: statusOK, Message: "credentials.toml mode 0600"}
	}
	return check{
		Category: "environment",
		Status:   statusWarn,
		Message:  fmt.Sprintf("credentials.toml mode is %#o, expected 0600 (`chmod 600 %s`)", mode, path),
	}
}

// --- rendering -----------------------------------------------------------

var (
	doctorStyleOK   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	doctorStyleFail = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	doctorStyleWarn = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	doctorStyleSkip = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
)

func renderDoctor(results []check) error {
	var ok, fail, warn, skip int
	for _, r := range results {
		tag := r.Status.tag()
		switch r.Status {
		case statusOK:
			tag = doctorStyleOK.Render(tag)
			ok++
		case statusFail:
			tag = doctorStyleFail.Render(tag)
			fail++
		case statusWarn:
			tag = doctorStyleWarn.Render(tag)
			warn++
		case statusSkip:
			tag = doctorStyleSkip.Render(tag)
			skip++
		}
		fmt.Printf("%s  %s  %s\n", tag, padRight(r.Category, 16), r.Message)
	}

	fmt.Println()
	parts := []string{fmt.Sprintf("%d ok", ok)}
	if fail > 0 {
		parts = append(parts, fmt.Sprintf("%d fail", fail))
	}
	if warn > 0 {
		parts = append(parts, fmt.Sprintf("%d warn", warn))
	}
	if skip > 0 {
		parts = append(parts, fmt.Sprintf("%d skip", skip))
	}
	summary := fmt.Sprintf("%d checks: %s", len(results), strings.Join(parts, ", "))
	switch {
	case fail > 0:
		fmt.Println(doctorStyleFail.Render(summary + ". ✗"))
		return errors.New("doctor reported failures")
	case warn > 0:
		fmt.Println(doctorStyleWarn.Render(summary + ". ⚠"))
	default:
		fmt.Println(doctorStyleOK.Render(summary + ". ✓"))
	}
	return nil
}

// padRight returns s padded with spaces to width. Cosmetic alignment only.
func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}
