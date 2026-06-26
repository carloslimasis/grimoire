package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/download"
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
	if err := syncPlatform(context.Background(), fp, cfg, 0); err != nil {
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
	if err := syncPlatform(context.Background(), fp, newCfg(t), 0); err != nil {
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
	if err := syncPlatform(context.Background(), fp, newCfg(t), 0); err != nil {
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
	if err := syncPlatform(context.Background(), fp, cfg, 0); err != nil {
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
	err := syncPlatform(context.Background(), fp, newCfg(t), 0)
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
	if err := syncPlatform(context.Background(), fp, cfg, 0); err != nil {
		t.Fatalf("syncPlatform: %v", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "new" {
		t.Errorf("file content = %q, want %q (force should overwrite)", got, "new")
	}
}

func TestPickFormat(t *testing.T) {
	tests := []struct {
		name      string
		available []string
		preferred []string
		want      string
	}{
		{"first preference wins", []string{"epub", "pdf"}, []string{"epub", "pdf"}, "epub"},
		{"fallback to second preference", []string{"pdf", "mobi"}, []string{"epub", "pdf"}, "pdf"},
		{"case-insensitive match", []string{"EPUB"}, []string{"epub"}, "epub"},
		{"no match returns empty", []string{"djvu"}, []string{"epub", "pdf"}, ""},
		{"empty preferred returns empty", []string{"epub"}, nil, ""},
		{"empty available returns empty", nil, []string{"epub"}, ""},
		{"preference order is honoured", []string{"pdf", "epub"}, []string{"epub", "pdf"}, "epub"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pickFormat(tt.available, tt.preferred); got != tt.want {
				t.Errorf("pickFormat(%v, %v) = %q, want %q", tt.available, tt.preferred, got, tt.want)
			}
		})
	}
}
