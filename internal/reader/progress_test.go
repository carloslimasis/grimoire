package reader

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestLoadProgressMissingFileIsEmptyNotError(t *testing.T) {
	dir := t.TempDir()
	p, err := loadProgress(dir)
	if err != nil {
		t.Fatalf("loadProgress on a missing file should not error, got: %v", err)
	}
	if p.Books == nil || len(p.Books) != 0 {
		t.Fatalf("got %+v, want an empty-but-non-nil Books map", p)
	}
}

func TestSaveAndLoadProgressRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := &Progress{Books: map[string]BookProgress{
		"manning/Real_Book.epub": {
			Format:    "epub",
			Location:  "epubcfi(/6/4!/4/2/1:0)",
			UpdatedAt: "2024-01-02T00:00:00Z",
			OpenedAt:  "2024-01-01T00:00:00Z",
		},
	}}
	if err := saveProgress(dir, want); err != nil {
		t.Fatalf("saveProgress: %v", err)
	}

	got, err := loadProgress(dir)
	if err != nil {
		t.Fatalf("loadProgress: %v", err)
	}
	bp, ok := got.Books["manning/Real_Book.epub"]
	if !ok {
		t.Fatalf("got %+v, missing the saved book", got)
	}
	if bp != want.Books["manning/Real_Book.epub"] {
		t.Errorf("got %+v, want %+v", bp, want.Books["manning/Real_Book.epub"])
	}
}

func TestSaveProgressFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file mode bits are not meaningful on Windows")
	}
	dir := t.TempDir()
	if err := saveProgress(dir, &Progress{Books: map[string]BookProgress{}}); err != nil {
		t.Fatalf("saveProgress: %v", err)
	}
	info, err := os.Stat(progressPath(dir))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode = %o, want 0600", got)
	}
}

func TestSaveProgressDoesNotLeakTempFiles(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 3; i++ {
		if err := saveProgress(dir, &Progress{Books: map[string]BookProgress{}}); err != nil {
			t.Fatalf("saveProgress #%d: %v", i, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != progressFileName {
		t.Fatalf("dir contains %v, want exactly [%s] (no leftover .tmp-* files)", entries, progressFileName)
	}
}

// TestConcurrentProgressWrites exercises Server's progress mutex under
// concurrent HTTP-handler-equivalent calls. Run with -race: a missing or
// misplaced lock in saveLocation/saveOpened would show up as a data race
// here, not as a functional test failure.
func TestConcurrentProgressWrites(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, filepath.Join(dir, "manning", "Real_Book.epub"), "epub-bytes")
	mustWriteFile(t, filepath.Join(dir, "leanpub", "Other_Book.pdf"), "pdf-bytes")
	srv, err := NewServer(dir, t.TempDir())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	books := srv.booksSnapshot()
	if len(books) != 2 {
		t.Fatalf("expected 2 seeded books, got %d", len(books))
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		for _, b := range books {
			wg.Add(1)
			go func(b Book) {
				defer wg.Done()
				_ = srv.saveLocation(b, position{Location: "loc"})
				_ = srv.saveOpened(b)
			}(b)
		}
	}
	wg.Wait()

	for _, b := range books {
		wp := srv.withProgress(b)
		if wp.Progress == nil || wp.Progress.Location != "loc" || wp.Progress.OpenedAt == "" {
			t.Errorf("book %s missing expected progress after concurrent writes: %+v", b.ID, wp.Progress)
		}
	}
}
