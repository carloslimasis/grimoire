package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/notify"
	"github.com/carloslimasis/grimoire/internal/platform"
	"github.com/carloslimasis/grimoire/internal/platform/casadocodigo"
	"github.com/carloslimasis/grimoire/internal/platform/humblebundle"
	"github.com/carloslimasis/grimoire/internal/platform/leanpub"
	"github.com/carloslimasis/grimoire/internal/platform/manning"
	"github.com/carloslimasis/grimoire/internal/platform/pragprog"
	"github.com/carloslimasis/grimoire/internal/sidecar"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
)

var (
	forceDownload bool
	verbose       bool
)

var syncCmd = &cobra.Command{
	Use:       "sync [platform]",
	Short:     "Download all purchased ebooks (all platforms or one)",
	Args:      cobra.MaximumNArgs(1),
	ValidArgs: platformNames,
	RunE:      runSync,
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

	results, err := initPlatforms(platformSpecs(ctx, creds), args)
	if err != nil {
		return err
	}
	delay := time.Duration(cfg.DelayBetweenRequests) * time.Second

	stats := make([]platformStats, 0, len(results))
	initialized := 0
	for _, r := range results {
		if r.err != nil {
			// One platform failing to start (expired session, rejected login,
			// site change) must not cost the user every other platform's sync:
			// report it, record it for the summary, and move on.
			ui.Failure(fmt.Sprintf("%s: initialization failed: %v", r.name, r.err))
			stats = append(stats, platformStats{Name: r.name, FetchError: true})
			continue
		}
		initialized++
		p := r.platform
		s, err := syncPlatform(ctx, p, cfg, delay)
		if err != nil {
			ui.Failure(fmt.Sprintf("%s: %v", p.Name(), err))
			// Record a fully-failed platform so the post-sync summary still
			// mentions it (a fetch-library failure isn't per-book but the
			// notification should still surface that the platform didn't run).
			s.Name = p.Name()
			s.FetchError = true
		}
		stats = append(stats, s)
	}

	sendNotification(ctx, cfg.Notifications.Channel, stats)
	if initialized == 0 {
		return fmt.Errorf("no platform could be initialized")
	}
	return nil
}

// platformStats aggregates one platform's outcome so the post-sync
// notification can describe the whole run on one line.
type platformStats struct {
	Name            string
	Downloaded      int
	Updated         int // a newer Edition replaced an existing file (overwrite/keep-both)
	UpdateAvailable int // a newer Edition exists but was left in place (report-only)
	Skipped         int
	Failed          int
	FetchError      bool // true when the platform's library fetch itself failed
}

func syncPlatform(ctx context.Context, p platform.Platform, cfg *config.Config, delay time.Duration) (platformStats, error) {
	ui.Header(fmt.Sprintf("Syncing %s...", ui.Platform(p.Name())))
	stats := platformStats{Name: p.Name()}
	policy := resolvePolicy(cfg)

	ui.Step("fetching library...")
	books, err := p.Books(ctx)
	if err != nil {
		return stats, fmt.Errorf("fetching library: %w", err)
	}
	ui.Step(fmt.Sprintf("found %d books", len(books)))

	var failures []string

	for _, book := range books {
		formats := pickFormats(book.Formats, cfg.Formats)
		if len(formats) == 0 {
			ui.Skip(fmt.Sprintf("%s %s", book.Title, ui.Dim("(no preferred format)")))
			stats.Skipped++
			continue
		}

		// Download every preferred format the book offers, not just the first,
		// so formats=["epub","pdf"] fetches both files when both are available.
		for _, format := range formats {
			label := book.Title + " " + ui.Dim("("+format+")")
			destPath := filepath.Join(cfg.LibraryDir, p.Name(), sanitize(book.Title)+"."+format)

			// Decide whether an existing file should be left alone, and if not,
			// how to make room for a newer Edition. isUpdate distinguishes
			// "replaced a stale Edition" from a first-time download.
			isUpdate := false
			if _, statErr := os.Stat(destPath); statErr == nil && !forceDownload {
				switch editionAction(cfg, policy, book, destPath) {
				case actionSkip:
					ui.Skip(label)
					stats.Skipped++
					continue
				case actionReport:
					ui.Warning(fmt.Sprintf("update available: %s", label))
					stats.UpdateAvailable++
					continue
				case actionArchive:
					if err := archiveExisting(destPath); err != nil {
						ui.Failure(fmt.Sprintf("%s (archiving previous edition: %v)", label, err))
						failures = append(failures, fmt.Sprintf("%s (%s)", book.Title, format))
						stats.Failed++
						continue
					}
					isUpdate = true
				case actionOverwrite:
					isUpdate = true
				}
			}

			attempts, err := download.WithRetry(ctx, func() error {
				return p.Download(ctx, book, format, destPath)
			})

			if err != nil {
				ui.Failure(fmt.Sprintf("%s (after %d attempts: %v)", label, attempts, err))
				failures = append(failures, fmt.Sprintf("%s (%s)", book.Title, format))
				stats.Failed++
			} else {
				writeSidecar(cfg, p.Name(), book, format, destPath)
				if isUpdate {
					ui.Success(label + " " + ui.Dim("(updated)"))
					stats.Updated++
				} else {
					ui.Success(label)
					stats.Downloaded++
				}
			}

			time.Sleep(delay)
		}
	}

	ui.SyncSummary(p.Name(), stats.Downloaded, stats.Updated, stats.Skipped, stats.UpdateAvailable, stats.Failed)
	ui.FailureSummary(failures)
	return stats, nil
}

// editionResult is what Sync should do with a book whose file already exists.
type editionResult int

const (
	actionSkip      editionResult = iota // on disk and current — leave it
	actionOverwrite                      // newer Edition: replace the file in place
	actionArchive                        // newer Edition: keep-both, archive then replace
	actionReport                         // newer Edition: report-only, just note it
)

// editionAction decides what to do with a book already present on disk, given
// the Edition signal and configured Update Policy. It only runs when the file
// exists and --force is off. Without Edition detection (or a Platform that
// exposes no signal) it preserves the historical "skip if file exists" rule.
func editionAction(cfg *config.Config, policy string, book platform.Book, destPath string) editionResult {
	if !cfg.EditionDetection || book.EditionSignal == "" {
		return actionSkip
	}

	side, err := sidecar.Load(destPath)
	switch {
	case err != nil:
		// Corrupt/unreadable sidecar → Edition unknown; re-fetch to self-heal.
		ui.Warning(fmt.Sprintf("%s: unreadable edition metadata (%v); re-downloading", book.Title, err))
	case side != nil && side.EditionSignal == book.EditionSignal:
		return actionSkip // on disk and current
	}

	// A newer Edition exists (or the sidecar is missing/unknown).
	switch policy {
	case config.PolicyReportOnly:
		return actionReport
	case config.PolicyKeepBoth:
		return actionArchive
	default:
		return actionOverwrite
	}
}

// resolvePolicy returns a valid Update Policy, warning once and falling back to
// overwrite if config holds an unrecognised value.
func resolvePolicy(cfg *config.Config) string {
	switch cfg.UpdatePolicy {
	case config.PolicyOverwrite, config.PolicyReportOnly, config.PolicyKeepBoth:
		return cfg.UpdatePolicy
	case "":
		return config.PolicyOverwrite
	default:
		ui.Warning(fmt.Sprintf("unknown update_policy %q; using %q", cfg.UpdatePolicy, config.PolicyOverwrite))
		return config.PolicyOverwrite
	}
}

// archiveExisting implements the keep-both policy: it renames the current file
// to "<name>.<YYYY-MM-DD><ext>" (date taken from the file's mtime, i.e. when the
// old Edition was downloaded) so the fresh Edition can take the canonical name.
// A same-day collision gets a numeric suffix.
func archiveExisting(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	date := info.ModTime().UTC().Format("2006-01-02")
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)

	archived := fmt.Sprintf("%s.%s%s", base, date, ext)
	for i := 1; ; i++ {
		if _, err := os.Stat(archived); errors.Is(err, fs.ErrNotExist) {
			break
		}
		archived = fmt.Sprintf("%s.%s-%d%s", base, date, i, ext)
	}
	return os.Rename(path, archived)
}

// writeSidecar records the downloaded Edition next to the file, but only when
// Edition detection is on and the Platform supplied a signal. A write failure
// is a local warning, never a sync failure: a missing sidecar self-heals on the
// next run (treated as "Edition unknown" → re-download).
func writeSidecar(cfg *config.Config, platformName string, book platform.Book, format, destPath string) {
	if !cfg.EditionDetection || book.EditionSignal == "" {
		return
	}
	err := sidecar.Save(destPath, sidecar.Meta{
		Platform:      platformName,
		BookID:        book.ID,
		Format:        format,
		EditionSignal: book.EditionSignal,
		DownloadedAt:  time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		ui.Warning(fmt.Sprintf("%s: could not write edition metadata: %v", book.Title, err))
	}
}

// sendNotification posts a one-line summary to the configured channel. An
// empty channel is a silent no-op. The send is best-effort: failures are
// surfaced as a local warning so the user can fix the channel URL, but
// they never fail the sync.
func sendNotification(ctx context.Context, channel string, stats []platformStats) {
	sender := notify.New(channel)
	if !sender.Enabled() {
		return
	}
	msg, priority := summariseRun(stats)
	if err := sender.Send(ctx, msg, priority); err != nil {
		ui.Warning(fmt.Sprintf("notification failed: %v", err))
	}
}

// summariseRun renders the run into a one-line summary and picks a
// priority. A boring run (nothing downloaded, nothing failed) is sent
// at Low priority so the user can silence weekly ticks without losing
// the loud ones that actually report new books or failures.
func summariseRun(stats []platformStats) (string, notify.Priority) {
	var totalDl, totalUp, totalAvail, totalFail int
	parts := make([]string, 0, len(stats))
	for _, s := range stats {
		switch {
		case s.FetchError:
			parts = append(parts, fmt.Sprintf("%s !fetch", s.Name))
			totalFail++
		case s.Downloaded == 0 && s.Updated == 0 && s.UpdateAvailable == 0 && s.Failed == 0:
			// Omit silent platforms from the per-platform breakdown to keep
			// the line short; the "no changes" branch below handles the
			// all-quiet case.
		default:
			// e.g. "manning +2 ~1 ?3 (1 fail)": new, updated, update-available, failed.
			seg := fmt.Sprintf("%s +%d", s.Name, s.Downloaded)
			if s.Updated > 0 {
				seg += fmt.Sprintf(" ~%d", s.Updated)
			}
			if s.UpdateAvailable > 0 {
				seg += fmt.Sprintf(" ?%d", s.UpdateAvailable)
			}
			if s.Failed > 0 {
				seg += fmt.Sprintf(" (%d fail)", s.Failed)
			}
			parts = append(parts, seg)
		}
		totalDl += s.Downloaded
		totalUp += s.Updated
		totalAvail += s.UpdateAvailable
		totalFail += s.Failed
	}

	if totalDl == 0 && totalUp == 0 && totalAvail == 0 && totalFail == 0 {
		return fmt.Sprintf("no changes (%s)", joinPlatformNames(stats)), notify.PriorityLow
	}
	return strings.Join(parts, ", "), notify.PriorityDefault
}

func joinPlatformNames(stats []platformStats) string {
	names := make([]string, 0, len(stats))
	for _, s := range stats {
		names = append(names, s.Name)
	}
	return strings.Join(names, ", ")
}

// platformSpec describes one store: whether the user configured it and how
// to construct it. Construction is deferred so initPlatforms only pays for
// (and only risks failing on) the platforms actually selected.
type platformSpec struct {
	name       string
	configured bool
	build      func() (platform.Platform, error)
}

// initResult is the outcome of constructing one selected platform: exactly
// one of platform and err is set.
type initResult struct {
	name     string
	platform platform.Platform
	err      error
}

// platformSpecs lists every supported store in sync order.
func platformSpecs(ctx context.Context, creds *config.Credentials) []platformSpec {
	return []platformSpec{
		{
			name:       "manning",
			configured: creds.Manning.Email != "",
			build: func() (platform.Platform, error) {
				return manning.New(creds.Manning.Email, creds.Manning.Password)
			},
		},
		{
			name:       "pragprog",
			configured: creds.Pragprog.Email != "",
			build: func() (platform.Platform, error) {
				return pragprog.New(ctx, creds.Pragprog.Email, creds.Pragprog.Password)
			},
		},
		{
			name:       "casa-do-codigo",
			configured: creds.CasaDoCodigo.Email != "",
			build: func() (platform.Platform, error) {
				return casadocodigo.New(creds.CasaDoCodigo.Email, creds.CasaDoCodigo.OrderNumber)
			},
		},
		{
			name:       "humble-bundle",
			configured: creds.HumbleBundle.SessionCookie != "",
			build: func() (platform.Platform, error) {
				return humblebundle.New(creds.HumbleBundle.SessionCookie)
			},
		},
		{
			name:       "leanpub",
			configured: creds.Leanpub.Cookie != "",
			build: func() (platform.Platform, error) {
				return leanpub.New(creds.Leanpub.Cookie)
			},
		},
	}
}

// initPlatforms constructs every configured platform matching filter (all of
// them when filter is empty), in spec order. A platform that fails to
// construct is returned as a result with err set rather than aborting the
// rest. The only error returned is "nothing to sync": no configured platform
// matched the filter.
func initPlatforms(specs []platformSpec, filter []string) ([]initResult, error) {
	selected := ""
	if len(filter) > 0 {
		name, err := resolvePlatformName(filter[0])
		if err != nil {
			return nil, err
		}
		selected = name
	}
	want := func(name string) bool { return selected == "" || selected == name }

	var results []initResult
	for _, spec := range specs {
		if !want(spec.name) || !spec.configured {
			continue
		}
		p, err := spec.build()
		if err != nil {
			results = append(results, initResult{name: spec.name, err: err})
			continue
		}
		results = append(results, initResult{name: spec.name, platform: p})
	}

	if len(results) == 0 {
		if selected != "" {
			return nil, fmt.Errorf("%s has no credentials — run `grimoire config set-credentials %s` first", selected, selected)
		}
		return nil, fmt.Errorf("no configured platforms found — run `grimoire config set-credentials` first")
	}
	return results, nil
}

// pickFormats returns every preferred format the book offers, in preference
// order. Empty when none of the preferred formats are available.
func pickFormats(available, preferred []string) []string {
	var out []string
	for _, pref := range preferred {
		for _, avail := range available {
			if strings.EqualFold(pref, avail) {
				out = append(out, strings.ToLower(pref))
				break
			}
		}
	}
	return out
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
