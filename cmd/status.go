package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show a read-only inventory of configured platforms and the local library",
	Long: `Print a snapshot of grimoire's current configuration and the books already
present on disk per platform. Does not touch the network, the OS keychain
auth flow, or the browser — it only reads config and walks the library
directory. Use ` + "`grimoire doctor`" + ` (planned) for the connectivity / auth check.`,
	RunE: runStatus,
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

// bookExtensions lists the file extensions counted as "books" when inventorying
// a platform directory. Anything else (e.g., supplementary zip files, sidecar
// metadata) is excluded so the count reflects what the user actually reads.
var bookExtensions = map[string]bool{
	".epub": true,
	".pdf":  true,
	".mobi": true,
}

// platformInfo captures one row of the status output.
type platformInfo struct {
	Name       string
	Slug       string
	Configured bool
	Detail     string // platform-specific addendum (e.g., HB key count)
	BookCount  int
	NewestMod  time.Time
}

func runStatus(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}

	platforms := []platformInfo{
		{
			Name:       "Manning",
			Slug:       "manning",
			Configured: creds.Manning.Email != "" && creds.Manning.Password != "",
		},
		{
			Name:       "Pragprog",
			Slug:       "pragprog",
			Configured: creds.Pragprog.Email != "" && creds.Pragprog.Password != "",
		},
		{
			Name:       "Casa do Código",
			Slug:       "casa-do-codigo",
			Configured: creds.CasaDoCodigo.Email != "" && creds.CasaDoCodigo.OrderNumber != "",
		},
		{
			Name:       "Humble Bundle",
			Slug:       "humble-bundle",
			Configured: len(creds.HumbleBundle.OrderKeys) > 0 && creds.HumbleBundle.SessionCookie != "",
			Detail:     humbleBundleDetail(creds.HumbleBundle),
		},
		{
			Name:       "Leanpub",
			Slug:       "leanpub",
			Configured: creds.Leanpub.Cookie != "",
			Detail:     leanpubDetail(creds.Leanpub),
		},
	}

	for i := range platforms {
		dir := filepath.Join(cfg.LibraryDir, platforms[i].Slug)
		platforms[i].BookCount, platforms[i].NewestMod = countLibraryBooks(dir)
	}

	renderStatus(cfg, platforms)
	return nil
}

// humbleBundleDetail summarises the Humble Bundle credentials as a one-line
// addendum: key count and session cookie state. Cookie validity isn't pinged
// from status (that's doctor's job); we only report presence.
func humbleBundleDetail(c config.HumbleCredentials) string {
	parts := make([]string, 0, 2)
	switch n := len(c.OrderKeys); n {
	case 0:
		parts = append(parts, "no order keys")
	case 1:
		parts = append(parts, "1 order key")
	default:
		parts = append(parts, fmt.Sprintf("%d order keys", n))
	}
	if c.SessionCookie != "" {
		parts = append(parts, "session cookie present")
	} else {
		parts = append(parts, "no session cookie")
	}
	return strings.Join(parts, ", ")
}

// leanpubDetail summarises the Leanpub credentials. Like the Humble Bundle
// helper, this only reports presence — actual cookie validity is doctor's
// job, not status's.
func leanpubDetail(c config.LeanpubCredentials) string {
	if c.Cookie == "" {
		return "no cookie"
	}
	return "cookie present"
}

// countLibraryBooks reads dir and returns (count, newest-mtime) for files whose
// extension is in bookExtensions. A missing or unreadable dir returns
// (0, zero-time) — the caller treats that as "never synced" without errors.
// Subdirectories (including the planned `.grimoire/` sidecar dir) are ignored.
func countLibraryBooks(dir string) (int, time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, time.Time{}
	}
	var count int
	var newest time.Time
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !bookExtensions[ext] {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		count++
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return count, newest
}

func renderStatus(cfg *config.Config, platforms []platformInfo) {
	ui.Header("Configuration")
	fmt.Printf("  Config dir:   %s\n", config.Dir())
	fmt.Printf("  Library dir:  %s\n", cfg.LibraryDir)
	fmt.Printf("  Formats:      %s\n", strings.Join(cfg.Formats, ", "))
	fmt.Println()

	ui.Header("Local library")
	for _, p := range platforms {
		fmt.Print("  " + ui.Platform(p.Name) + ":  ")
		switch {
		case !p.Configured:
			fmt.Println(ui.Dim("not configured"))
		case p.BookCount == 0:
			line := "0 books " + ui.Dim("(never synced)")
			if p.Detail != "" {
				line += " " + ui.Dim("— "+p.Detail)
			}
			fmt.Println(line)
		default:
			line := fmt.Sprintf("%d books %s", p.BookCount, ui.Dim("(newest: "+humanizeTimeAgo(p.NewestMod)+")"))
			if p.Detail != "" {
				line += " " + ui.Dim("— "+p.Detail)
			}
			fmt.Println(line)
		}
	}
}

// humanizeTimeAgo turns an instant into a friendly "X ago" phrase. It uses
// rough buckets (no minutes/seconds) because the relevant question for grimoire
// is "did I sync recently?", not "was it 3 minutes ago?".
func humanizeTimeAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < 24*time.Hour:
		return "today"
	case d < 48*time.Hour:
		return "1 day ago"
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	case d < 60*24*time.Hour:
		return "1 month ago"
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%d months ago", int(d.Hours()/24/30))
	case d < 2*365*24*time.Hour:
		return "1 year ago"
	default:
		return fmt.Sprintf("%d years ago", int(d.Hours()/24/365))
	}
}
