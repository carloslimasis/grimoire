package cmd

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/platform"
	"github.com/carloslimasis/grimoire/internal/sidecar"
)

// editionCfg builds a config with Edition detection on and the given policy.
func editionCfg(t *testing.T, policy string) *config.Config {
	t.Helper()
	c := newCfg(t)
	c.EditionDetection = true
	c.UpdatePolicy = policy
	return c
}

// seedBook writes an existing book file (and optionally its sidecar) under the
// fake platform's directory, returning the book's destination path.
func seedBook(t *testing.T, cfg *config.Config, title, format, content, signal string) string {
	t.Helper()
	dir := filepath.Join(cfg.LibraryDir, "fake")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, sanitize(title)+"."+format)
	if err := os.WriteFile(dest, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if signal != "" {
		if err := sidecar.Save(dest, sidecar.Meta{
			Platform: "fake", Format: format, EditionSignal: signal,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return dest
}

func bookWith(title, format, signal string) platform.Book {
	return platform.Book{Title: title, Formats: []string{format}, EditionSignal: signal}
}

// fakeWriting returns a fakePlatform whose Download writes content to destPath.
func fakeWriting(books []platform.Book, content string) *fakePlatform {
	return &fakePlatform{
		name:  "fake",
		books: books,
		downloadFn: func(_ platform.Book, _, destPath string) error {
			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				return err
			}
			return os.WriteFile(destPath, []byte(content), 0o600)
		},
	}
}

func TestEdition_currentEditionSkips(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := editionCfg(t, config.PolicyOverwrite)
	dest := seedBook(t, cfg, "Data Intensive", "epub", "old", "v1")

	fp := fakeWriting([]platform.Book{bookWith("Data Intensive", "epub", "v1")}, "new")
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}

	if stats.Skipped != 1 || stats.Updated != 0 || stats.Downloaded != 0 {
		t.Errorf("stats = %+v, want skipped=1", stats)
	}
	if got, _ := os.ReadFile(dest); string(got) != "old" {
		t.Errorf("file content = %q, want untouched %q", got, "old")
	}
}

func TestEdition_newerEditionOverwrites(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := editionCfg(t, config.PolicyOverwrite)
	dest := seedBook(t, cfg, "Data Intensive", "epub", "old", "v1")

	fp := fakeWriting([]platform.Book{bookWith("Data Intensive", "epub", "v2")}, "new")
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}

	if stats.Updated != 1 || stats.Downloaded != 0 || stats.Skipped != 0 {
		t.Errorf("stats = %+v, want updated=1", stats)
	}
	if got, _ := os.ReadFile(dest); string(got) != "new" {
		t.Errorf("file content = %q, want overwritten %q", got, "new")
	}
	// Sidecar must now record the new signal.
	side, err := sidecar.Load(dest)
	if err != nil || side == nil {
		t.Fatalf("sidecar load: %v (got %v)", err, side)
	}
	if side.EditionSignal != "v2" {
		t.Errorf("sidecar signal = %q, want v2", side.EditionSignal)
	}
}

func TestEdition_keepBothArchivesOld(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := editionCfg(t, config.PolicyKeepBoth)
	dest := seedBook(t, cfg, "Data Intensive", "epub", "old", "v1")

	fp := fakeWriting([]platform.Book{bookWith("Data Intensive", "epub", "v2")}, "new")
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}

	if stats.Updated != 1 {
		t.Errorf("stats = %+v, want updated=1", stats)
	}
	// Canonical name holds the new edition.
	if got, _ := os.ReadFile(dest); string(got) != "new" {
		t.Errorf("canonical file = %q, want %q", got, "new")
	}
	// An archived copy of the old edition must exist alongside.
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(dest), "Data_Intensive.*.epub"))
	var archived string
	for _, m := range matches {
		if m != dest {
			archived = m
		}
	}
	if archived == "" {
		t.Fatalf("no archived copy found; dir entries: %v", matches)
	}
	if got, _ := os.ReadFile(archived); string(got) != "old" {
		t.Errorf("archived file = %q, want old edition %q", got, "old")
	}
}

func TestEdition_reportOnlyLeavesFile(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := editionCfg(t, config.PolicyReportOnly)
	dest := seedBook(t, cfg, "Data Intensive", "epub", "old", "v1")

	fp := fakeWriting([]platform.Book{bookWith("Data Intensive", "epub", "v2")}, "new")
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}

	if stats.UpdateAvailable != 1 || stats.Updated != 0 || stats.Downloaded != 0 {
		t.Errorf("stats = %+v, want updateAvailable=1", stats)
	}
	if got, _ := os.ReadFile(dest); string(got) != "old" {
		t.Errorf("report-only must not touch the file; got %q", got)
	}
}

func TestEdition_missingSidecarReDownloads(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := editionCfg(t, config.PolicyOverwrite)
	// File exists but no sidecar → Edition unknown → re-download (self-heal).
	dest := seedBook(t, cfg, "Data Intensive", "epub", "old", "")

	fp := fakeWriting([]platform.Book{bookWith("Data Intensive", "epub", "v2")}, "new")
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Updated != 1 {
		t.Errorf("stats = %+v, want updated=1 (unknown edition re-downloads)", stats)
	}
	if got, _ := os.ReadFile(dest); string(got) != "new" {
		t.Errorf("file = %q, want re-downloaded %q", got, "new")
	}
}

func TestEdition_detectionOffPreservesSkip(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := newCfg(t) // a bare Config: detection off, as with edition_detection = false
	dest := seedBook(t, cfg, "Data Intensive", "epub", "old", "v1")

	fp := fakeWriting([]platform.Book{bookWith("Data Intensive", "epub", "v2")}, "new")
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Skipped != 1 || stats.Updated != 0 {
		t.Errorf("stats = %+v, want skipped=1 with detection off", stats)
	}
	if got, _ := os.ReadFile(dest); string(got) != "old" {
		t.Errorf("file changed with detection off: %q", got)
	}
}

func TestEdition_newBookWritesSidecar(t *testing.T) {
	silenceStdout(t)
	defer setRetryDelay(0)()
	forceDownload = false

	cfg := editionCfg(t, config.PolicyOverwrite)
	fp := fakeWriting([]platform.Book{bookWith("Brand New", "pdf", "v1")}, "data")
	stats, err := syncPlatform(context.Background(), fp, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Downloaded != 1 {
		t.Errorf("stats = %+v, want downloaded=1", stats)
	}
	dest := filepath.Join(cfg.LibraryDir, "fake", "Brand_New.pdf")
	side, err := sidecar.Load(dest)
	if err != nil || side == nil {
		t.Fatalf("sidecar should be written for new download: %v (%v)", err, side)
	}
	if side.EditionSignal != "v1" {
		t.Errorf("sidecar signal = %q, want v1", side.EditionSignal)
	}
}

func TestResolvePolicy(t *testing.T) {
	silenceStdout(t)
	tests := []struct{ in, want string }{
		{config.PolicyOverwrite, config.PolicyOverwrite},
		{config.PolicyReportOnly, config.PolicyReportOnly},
		{config.PolicyKeepBoth, config.PolicyKeepBoth},
		{"", config.PolicyOverwrite},
		{"bogus", config.PolicyOverwrite},
	}
	for _, tt := range tests {
		if got := resolvePolicy(&config.Config{UpdatePolicy: tt.in}); got != tt.want {
			t.Errorf("resolvePolicy(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestArchiveExisting_collisionSuffix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Book.epub")
	if err := os.WriteFile(path, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := archiveExisting(path); err != nil {
		t.Fatal(err)
	}
	// Recreate the canonical name and archive again on the same day.
	if err := os.WriteFile(path, []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := archiveExisting(path); err != nil {
		t.Fatal(err)
	}

	matches, _ := filepath.Glob(filepath.Join(dir, "Book.*.epub"))
	if len(matches) != 2 {
		t.Fatalf("want 2 archived copies after two same-day archives, got %d: %v", len(matches), matches)
	}
}
