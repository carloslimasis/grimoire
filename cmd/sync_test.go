package cmd

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/download"
	"github.com/carloslimasis/grimoire/internal/notify"
	"github.com/carloslimasis/grimoire/internal/platform"
)

func TestSanitize(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"Effective Go", "Effective_Go"},
		{"100 Go Mistakes and How to Avoid Them", "100_Go_Mistakes_and_How_to_Avoid_Them"},
		{"file/with\\bad:chars*?", "filewithbadchars"},
		{"keeps-hyphens_and_underscores.ext", "keeps-hyphens_and_underscores.ext"},
		{"  leading and trailing  ", "__leading_and_trailing__"},
		{"acentuação não permitida", "acentuao_no_permitida"}, // non-ASCII letters drop, spaces become underscores
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := sanitize(tt.in); got != tt.want {
				t.Errorf("sanitize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// setRetryDelay overrides the download package's backoff for the duration of a
// test (callers spread the returned restore via defer). We poke through the
// download.RetryDelay pointer instead of a setter function so the helper
// doesn't need to live in the download package's exported API as an
// unreachable function (which would trip the deadcode analyzer).
func setRetryDelay(d time.Duration) (restore func()) {
	orig := *download.RetryDelay
	*download.RetryDelay = func(int) time.Duration { return d }
	return func() { *download.RetryDelay = orig }
}

// fakePlatform is a hand-rolled platform.Platform double. We avoid mockery
// because the interface has only three methods and one consumer (this file).
type fakePlatform struct {
	name       string
	books      []platform.Book
	booksErr   error
	downloadFn func(book platform.Book, format, destPath string) error
	dlCounts   map[string]*int32 // per-title download attempts (for retry assertions)
}

func (f *fakePlatform) Name() string { return f.name }
func (f *fakePlatform) Books(context.Context) ([]platform.Book, error) {
	return f.books, f.booksErr
}

func (f *fakePlatform) Download(_ context.Context, book platform.Book, format, destPath string) error {
	if f.dlCounts != nil {
		if c, ok := f.dlCounts[book.Title]; ok {
			atomic.AddInt32(c, 1)
		}
	}
	if f.downloadFn == nil {
		return nil
	}
	return f.downloadFn(book, format, destPath)
}

func newCfg(t *testing.T) *config.Config {
	t.Helper()
	return &config.Config{
		Formats:    []string{"epub", "pdf"},
		LibraryDir: t.TempDir(),
	}
}

// silenceStdout swaps os.Stdout for a discarded pipe so the UI helpers don't
// spam test output. The restore runs via t.Cleanup.
func silenceStdout(t *testing.T) {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := r.Read(buf); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		w.Close()
		r.Close()
		os.Stdout = orig
	})
}

func TestSyncPlatform_downloadsAndSkipsExisting(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()

	forceDownload = false
	t.Cleanup(func() { forceDownload = false })

	cfg := newCfg(t)
	// Pre-create one of the destination files so it is reported as already
	// present and skipped.
	platDir := filepath.Join(cfg.LibraryDir, "fake")
	if err := os.MkdirAll(platDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(platDir, "Existing_Book.epub")
	if err := os.WriteFile(existing, []byte("already"), 0o600); err != nil {
		t.Fatal(err)
	}

	fp := &fakePlatform{
		name: "fake",
		books: []platform.Book{
			{Title: "New Book", Formats: []string{"epub"}},
			{Title: "Existing Book", Formats: []string{"epub"}},
		},
		downloadFn: func(_ platform.Book, _, destPath string) error {
			return os.WriteFile(destPath, []byte("fresh"), 0o600)
		},
	}
	if _, err := syncPlatform(context.Background(), fp, cfg, 0); err != nil {
		t.Fatalf("syncPlatform: %v", err)
	}

	// The downloaded book must exist; the existing one untouched.
	newPath := filepath.Join(platDir, "New_Book.epub")
	if _, err := os.Stat(newPath); err != nil {
		t.Errorf("expected %s to exist after download: %v", newPath, err)
	}
	got, _ := os.ReadFile(existing)
	if string(got) != "already" {
		t.Errorf("existing file was overwritten: %q", got)
	}
}

func TestSyncPlatform_downloadsAllPreferredFormats(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false
	t.Cleanup(func() { forceDownload = false })

	cfg := newCfg(t) // Formats: ["epub", "pdf"]
	fp := &fakePlatform{
		name: "fake",
		books: []platform.Book{
			{Title: "Both Formats", Formats: []string{"epub", "pdf"}},
			{Title: "Epub Only", Formats: []string{"epub"}},
		},
		downloadFn: func(_ platform.Book, _, destPath string) error {
			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				return err
			}
			return os.WriteFile(destPath, []byte("x"), 0o600)
		},
	}
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatalf("syncPlatform: %v", err)
	}

	// Three files: epub+pdf for the first book, epub for the second.
	if stats.Downloaded != 3 {
		t.Errorf("Downloaded = %d, want 3 (both formats of book 1 + epub of book 2)", stats.Downloaded)
	}
	platDir := filepath.Join(cfg.LibraryDir, "fake")
	for _, name := range []string{"Both_Formats.epub", "Both_Formats.pdf", "Epub_Only.epub"} {
		if _, err := os.Stat(filepath.Join(platDir, name)); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}
}

func TestSyncPlatform_skipsBooksWithNoPreferredFormat(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	var downloaded int32
	fp := &fakePlatform{
		name: "fake",
		books: []platform.Book{
			{Title: "Only Mobi", Formats: []string{"mobi"}}, // not in [epub, pdf]
		},
		downloadFn: func(platform.Book, string, string) error {
			atomic.AddInt32(&downloaded, 1)
			return nil
		},
	}
	if _, err := syncPlatform(context.Background(), fp, newCfg(t), 0); err != nil {
		t.Fatalf("syncPlatform: %v", err)
	}
	if downloaded != 0 {
		t.Errorf("expected Download not to be called when no preferred format, called %d times", downloaded)
	}
}

func TestSyncPlatform_retriesThenGivesUp(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	var calls int32
	fp := &fakePlatform{
		name: "fake",
		books: []platform.Book{
			{Title: "Flaky Book", Formats: []string{"epub"}},
		},
		downloadFn: func(platform.Book, string, string) error {
			atomic.AddInt32(&calls, 1)
			return errors.New("network down")
		},
	}
	if _, err := syncPlatform(context.Background(), fp, newCfg(t), 0); err != nil {
		t.Fatalf("syncPlatform should not return an error on per-book failure: %v", err)
	}
	if calls != 3 { // WithRetry exhausts at maxRetries=3
		t.Errorf("Download called %d times, want 3 (full retry budget)", calls)
	}
}

func TestSyncPlatform_retriesUntilSuccess(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := newCfg(t)
	var calls int32
	fp := &fakePlatform{
		name: "fake",
		books: []platform.Book{
			{Title: "Eventually Works", Formats: []string{"pdf"}},
		},
		downloadFn: func(_ platform.Book, _, destPath string) error {
			n := atomic.AddInt32(&calls, 1)
			if n < 2 {
				return errors.New("transient")
			}
			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				return err
			}
			return os.WriteFile(destPath, []byte("ok"), 0o600)
		},
	}
	if _, err := syncPlatform(context.Background(), fp, cfg, 0); err != nil {
		t.Fatalf("syncPlatform: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls=%d, want 2 (one retry after transient failure)", calls)
	}
	if _, err := os.Stat(filepath.Join(cfg.LibraryDir, "fake", "Eventually_Works.pdf")); err != nil {
		t.Errorf("expected destination to exist after successful retry: %v", err)
	}
}

func TestSyncPlatform_booksFetchErrorIsWrapped(t *testing.T) {
	silenceStdout(t)
	fp := &fakePlatform{
		name:     "fake",
		booksErr: errors.New("library down"),
	}
	_, err := syncPlatform(context.Background(), fp, newCfg(t), 0)
	if err == nil {
		t.Fatal("expected error when Books() fails")
	}
	if !errors.Is(err, fp.booksErr) {
		t.Errorf("error chain lost original: %v", err)
	}
}

func TestSyncPlatform_forceRedownloadsExistingFile(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()

	forceDownload = true
	t.Cleanup(func() { forceDownload = false })

	cfg := newCfg(t)
	platDir := filepath.Join(cfg.LibraryDir, "fake")
	if err := os.MkdirAll(platDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(platDir, "Book.epub")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	fp := &fakePlatform{
		name:  "fake",
		books: []platform.Book{{Title: "Book", Formats: []string{"epub"}}},
		downloadFn: func(_ platform.Book, _, destPath string) error {
			return os.WriteFile(destPath, []byte("new"), 0o600)
		},
	}
	if _, err := syncPlatform(context.Background(), fp, cfg, 0); err != nil {
		t.Fatalf("syncPlatform: %v", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "new" {
		t.Errorf("file content = %q, want %q (force should overwrite)", got, "new")
	}
}

func TestSummariseRun(t *testing.T) {
	tests := []struct {
		name         string
		stats        []platformStats
		wantMsg      string
		wantPriority notify.Priority
	}{
		{
			name: "single platform with downloads is default priority",
			stats: []platformStats{
				{Name: "leanpub", Downloaded: 11, Skipped: 3},
			},
			wantMsg:      "leanpub +11",
			wantPriority: notify.PriorityDefault,
		},
		{
			name: "multiple platforms list only the noisy ones",
			stats: []platformStats{
				{Name: "manning", Downloaded: 2},
				{Name: "pragprog", Skipped: 5}, // silent — must not appear in breakdown
				{Name: "leanpub", Downloaded: 11, Failed: 1},
			},
			wantMsg:      "manning +2, leanpub +11 (1 fail)",
			wantPriority: notify.PriorityDefault,
		},
		{
			name: "all platforms quiet → low priority and a 'no changes' summary",
			stats: []platformStats{
				{Name: "manning", Skipped: 4},
				{Name: "leanpub", Skipped: 14},
			},
			wantMsg:      "no changes (manning, leanpub)",
			wantPriority: notify.PriorityLow,
		},
		{
			name: "fetch error surfaces with !fetch marker and default priority",
			stats: []platformStats{
				{Name: "humble-bundle", FetchError: true},
				{Name: "leanpub", Downloaded: 3},
			},
			wantMsg:      "humble-bundle !fetch, leanpub +3",
			wantPriority: notify.PriorityDefault,
		},
		{
			name: "only failures (no downloads) is still default priority",
			stats: []platformStats{
				{Name: "manning", Failed: 2},
			},
			wantMsg:      "manning +0 (2 fail)",
			wantPriority: notify.PriorityDefault,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotMsg, gotPriority := summariseRun(tt.stats)
			if gotMsg != tt.wantMsg {
				t.Errorf("msg = %q, want %q", gotMsg, tt.wantMsg)
			}
			if gotPriority != tt.wantPriority {
				t.Errorf("priority = %v, want %v", gotPriority, tt.wantPriority)
			}
		})
	}
}

func TestSendNotification_emptyChannelDoesNothing(t *testing.T) {
	silenceStdout(t)
	// Just must not panic / not warn. Reach for a server only so a regression
	// that drops the empty-channel guard is loud (the server call would 404).
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Error("notification with empty channel must not hit the network")
	}))
	t.Cleanup(srv.Close)

	sendNotification(context.Background(), "", []platformStats{{Name: "leanpub", Downloaded: 1}})
}

func TestSendNotification_postsSummaryToChannel(t *testing.T) {
	silenceStdout(t)
	var gotBody, gotPriority string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		gotPriority = r.Header.Get("Priority")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	sendNotification(context.Background(), srv.URL, []platformStats{
		{Name: "leanpub", Downloaded: 11, Failed: 1},
	})
	if gotBody != "leanpub +11 (1 fail)" {
		t.Errorf("body = %q, want %q", gotBody, "leanpub +11 (1 fail)")
	}
	if gotPriority != "" {
		t.Errorf("priority header = %q, want empty (default)", gotPriority)
	}
}

func TestSendNotification_quietRunIsLowPriority(t *testing.T) {
	silenceStdout(t)
	var gotPriority string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPriority = r.Header.Get("Priority")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	sendNotification(context.Background(), srv.URL, []platformStats{
		{Name: "leanpub", Skipped: 14},
	})
	if gotPriority != "low" {
		t.Errorf("priority = %q, want \"low\" for quiet run", gotPriority)
	}
}

func TestSendNotification_channelFailureWarnsButDoesNotPanic(t *testing.T) {
	silenceStdout(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	// We only need to assert this returns normally — the failure path
	// is a Warning print, not a panic and not a re-raised error.
	sendNotification(context.Background(), srv.URL, []platformStats{
		{Name: "leanpub", Downloaded: 1},
	})
}

func TestPickFormats(t *testing.T) {
	tests := []struct {
		name      string
		available []string
		preferred []string
		want      []string
	}{
		{"all preferred that are available", []string{"epub", "pdf"}, []string{"epub", "pdf"}, []string{"epub", "pdf"}},
		{"only the available subset", []string{"pdf", "mobi"}, []string{"epub", "pdf"}, []string{"pdf"}},
		{"case-insensitive match, normalised", []string{"EPUB"}, []string{"epub"}, []string{"epub"}},
		{"no match returns empty", []string{"djvu"}, []string{"epub", "pdf"}, nil},
		{"empty preferred returns empty", []string{"epub"}, nil, nil},
		{"empty available returns empty", nil, []string{"epub"}, nil},
		{"preference order is honoured", []string{"pdf", "epub"}, []string{"epub", "pdf"}, []string{"epub", "pdf"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pickFormats(tt.available, tt.preferred)
			if !equalStrings(got, tt.want) {
				t.Errorf("pickFormats(%v, %v) = %v, want %v", tt.available, tt.preferred, got, tt.want)
			}
		})
	}
}

func equalStrings(a, b []string) bool {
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

func TestInitPlatforms(t *testing.T) {
	okSpec := func(name string, built *[]string) platformSpec {
		return platformSpec{name: name, configured: true, build: func() (platform.Platform, error) {
			*built = append(*built, name)
			return &fakePlatform{name: name}, nil
		}}
	}
	failSpec := func(name string, built *[]string) platformSpec {
		return platformSpec{name: name, configured: true, build: func() (platform.Platform, error) {
			*built = append(*built, name)
			return nil, errors.New("login rejected")
		}}
	}
	unconfigured := func(name string, built *[]string) platformSpec {
		return platformSpec{name: name, build: func() (platform.Platform, error) {
			*built = append(*built, name)
			return &fakePlatform{name: name}, nil
		}}
	}

	t.Run("a failing platform does not abort the others", func(t *testing.T) {
		var built []string
		specs := []platformSpec{okSpec("manning", &built), failSpec("pragprog", &built), okSpec("casa-do-codigo", &built)}
		results, err := initPlatforms(specs, nil)
		if err != nil {
			t.Fatalf("initPlatforms: %v", err)
		}
		if len(results) != 3 {
			t.Fatalf("got %d results, want 3", len(results))
		}
		for i, want := range []string{"manning", "pragprog", "casa-do-codigo"} {
			if results[i].name != want {
				t.Errorf("results[%d].name = %q, want %q (spec order)", i, results[i].name, want)
			}
		}
		if results[1].err == nil || results[1].platform != nil {
			t.Errorf("pragprog result = %+v, want err and no platform", results[1])
		}
		if results[0].err != nil || results[2].err != nil {
			t.Errorf("healthy platforms reported errors: %v / %v", results[0].err, results[2].err)
		}
	})

	t.Run("unconfigured platforms are never built", func(t *testing.T) {
		var built []string
		specs := []platformSpec{unconfigured("manning", &built), okSpec("leanpub", &built)}
		results, err := initPlatforms(specs, nil)
		if err != nil {
			t.Fatalf("initPlatforms: %v", err)
		}
		if len(results) != 1 || results[0].name != "leanpub" {
			t.Errorf("results = %+v, want only leanpub", results)
		}
		if len(built) != 1 || built[0] != "leanpub" {
			t.Errorf("built = %v, want only leanpub", built)
		}
	})

	t.Run("filter selects one platform case-insensitively", func(t *testing.T) {
		var built []string
		specs := []platformSpec{okSpec("manning", &built), okSpec("pragprog", &built)}
		results, err := initPlatforms(specs, []string{"PragProg"})
		if err != nil {
			t.Fatalf("initPlatforms: %v", err)
		}
		if len(results) != 1 || results[0].name != "pragprog" {
			t.Errorf("results = %+v, want only pragprog", results)
		}
		if len(built) != 1 {
			t.Errorf("built = %v, want only the filtered platform constructed", built)
		}
	})

	t.Run("a failing filtered platform is still a result, not an error", func(t *testing.T) {
		var built []string
		results, err := initPlatforms([]platformSpec{failSpec("pragprog", &built)}, []string{"pragprog"})
		if err != nil {
			t.Fatalf("initPlatforms: %v", err)
		}
		if len(results) != 1 || results[0].err == nil {
			t.Errorf("results = %+v, want one failed result", results)
		}
	})

	t.Run("nothing configured is an error", func(t *testing.T) {
		var built []string
		_, err := initPlatforms([]platformSpec{unconfigured("manning", &built)}, nil)
		if err == nil {
			t.Fatal("want error when no platform is configured")
		}
	})

	t.Run("a known but unconfigured filter points at set-credentials for it", func(t *testing.T) {
		var built []string
		_, err := initPlatforms([]platformSpec{unconfigured("leanpub", &built)}, []string{"leanpub"})
		if err == nil || !strings.Contains(err.Error(), "set-credentials leanpub") {
			t.Fatalf("err = %v, want a hint to configure leanpub", err)
		}
	})

	t.Run("unknown filter is an error", func(t *testing.T) {
		var built []string
		_, err := initPlatforms([]platformSpec{okSpec("manning", &built)}, []string{"kindle"})
		if err == nil || !strings.Contains(err.Error(), "unknown platform") {
			t.Fatalf("err = %v, want an unknown platform error", err)
		}
		if len(built) != 0 {
			t.Errorf("built = %v, want nothing constructed", built)
		}
	})
}

func TestPlatformSpecs_coversEveryPlatformInOrder(t *testing.T) {
	specs := platformSpecs(context.Background(), &config.Credentials{})
	want := []string{"manning", "pragprog", "casa-do-codigo", "humble-bundle", "leanpub"}
	if len(specs) != len(want) {
		t.Fatalf("got %d specs, want %d", len(specs), len(want))
	}
	for i, spec := range specs {
		if spec.name != want[i] {
			t.Errorf("specs[%d].name = %q, want %q", i, spec.name, want[i])
		}
		if spec.configured {
			t.Errorf("%s: configured with empty credentials", spec.name)
		}
	}
}
