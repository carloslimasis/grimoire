package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/platform"
	"github.com/carloslimasis/grimoire/internal/platform/casadocodigo"
	"github.com/carloslimasis/grimoire/internal/platform/humblebundle"
	"github.com/carloslimasis/grimoire/internal/platform/leanpub"
	"github.com/carloslimasis/grimoire/internal/platform/manning"
	"github.com/carloslimasis/grimoire/internal/platform/pragprog"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
)

var (
	forceDownload bool
	verbose       bool
)

var syncCmd = &cobra.Command{
	Use:   "sync [platform]",
	Short: "Download all purchased ebooks (all platforms or one)",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSync,
}

func init() {
	syncCmd.Flags().BoolVar(&forceDownload, "force", false, "re-download books that already exist on disk")
	syncCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show step-by-step progress (useful for debugging hangs)")
}

func runSync(cmd *cobra.Command, args []string) error {
	ui.Verbose = verbose

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	platforms, err := buildPlatforms(ctx, creds, args)
	if err != nil {
		return err
	}
	delay := time.Duration(cfg.DelayBetweenRequests) * time.Second

	for _, p := range platforms {
		if err := syncPlatform(ctx, p, cfg, delay); err != nil {
			ui.Failure(fmt.Sprintf("%s: %v", p.Name(), err))
		}
	}
	return nil
}

func syncPlatform(ctx context.Context, p platform.Platform, cfg *config.Config, delay time.Duration) error {
	ui.Header(fmt.Sprintf("Syncing %s...", ui.Platform(p.Name())))

	ui.Step("fetching library...")
	books, err := p.Books(ctx)
	if err != nil {
		return fmt.Errorf("fetching library: %w", err)
	}
	ui.Step(fmt.Sprintf("found %d books", len(books)))

	var downloaded, skipped, failed int
	var failures []string

	for _, book := range books {
		format := pickFormat(book.Formats, cfg.Formats)
		if format == "" {
			ui.Skip(fmt.Sprintf("%s %s", book.Title, ui.Dim("(no preferred format)")))
			skipped++
			continue
		}

		destPath := filepath.Join(cfg.LibraryDir, p.Name(), sanitize(book.Title)+"."+format)

		if !forceDownload {
			if _, err := os.Stat(destPath); err == nil {
				ui.Skip(book.Title)
				skipped++
				continue
			}
		}

		attempts, err := download.WithRetry(ctx, func() error {
			return p.Download(ctx, book, format, destPath)
		})

		if err != nil {
			ui.Failure(fmt.Sprintf("%s (after %d attempts: %v)", book.Title, attempts, err))
			failures = append(failures, book.Title)
			failed++
		} else {
			ui.Success(book.Title)
			downloaded++
		}

		time.Sleep(delay)
	}

	ui.SyncSummary(p.Name(), downloaded, skipped, failed)
	ui.FailureSummary(failures)
	return nil
}

func buildPlatforms(ctx context.Context, creds *config.Credentials, filter []string) ([]platform.Platform, error) {
	want := func(name string) bool {
		if len(filter) == 0 {
			return true
		}
		return strings.EqualFold(filter[0], name)
	}

	var platforms []platform.Platform

	if want("manning") && creds.Manning.Email != "" {
		p, err := manning.New(creds.Manning.Email, creds.Manning.Password)
		if err != nil {
			return nil, fmt.Errorf("initializing Manning: %w", err)
		}
		platforms = append(platforms, p)
	}

	if want("pragprog") && creds.Pragprog.Email != "" {
		p, err := pragprog.New(ctx, creds.Pragprog.Email, creds.Pragprog.Password)
		if err != nil {
			return nil, fmt.Errorf("initializing Pragprog: %w", err)
		}
		platforms = append(platforms, p)
	}

	if want("casa-do-codigo") && creds.CasaDoCodigo.Email != "" {
		p, err := casadocodigo.New(creds.CasaDoCodigo.Email, creds.CasaDoCodigo.OrderNumber)
		if err != nil {
			return nil, fmt.Errorf("initializing Casa do Código: %w", err)
		}
		platforms = append(platforms, p)
	}

	if want("humble-bundle") && len(creds.HumbleBundle.OrderKeys) > 0 {
		p, err := humblebundle.New(creds.HumbleBundle.OrderKeys, creds.HumbleBundle.SessionCookie)
		if err != nil {
			return nil, fmt.Errorf("initializing Humble Bundle: %w", err)
		}
		platforms = append(platforms, p)
	}

	if want("leanpub") && creds.Leanpub.Cookie != "" {
		p, err := leanpub.New(creds.Leanpub.Cookie)
		if err != nil {
			return nil, fmt.Errorf("initializing Leanpub: %w", err)
		}
		platforms = append(platforms, p)
	}

	if len(platforms) == 0 {
		return nil, fmt.Errorf("no configured platforms found — run `grimoire config set-credentials` first")
	}
	return platforms, nil
}

func pickFormat(available, preferred []string) string {
	for _, pref := range preferred {
		for _, avail := range available {
			if strings.EqualFold(pref, avail) {
				return strings.ToLower(pref)
			}
		}
	}
	return ""
}

func sanitize(s string) string {
	var out strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			out.WriteRune(r)
		case r == ' ':
			out.WriteRune('_')
		}
	}
	return out.String()
}
