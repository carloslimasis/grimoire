package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
)

func TestHumanizeTimeAgo(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name     string
		instant  time.Time
		contains string
	}{
		{"just now", now.Add(-1 * time.Hour), "today"},
		{"23h ago", now.Add(-23 * time.Hour), "today"},
		{"yesterday", now.Add(-30 * time.Hour), "1 day ago"},
		{"3 days ago", now.Add(-3 * 24 * time.Hour), "3 days ago"},
		{"29 days ago still days", now.Add(-29 * 24 * time.Hour), "29 days ago"},
		{"40 days ago", now.Add(-40 * 24 * time.Hour), "1 month ago"},
		{"100 days ago", now.Add(-100 * 24 * time.Hour), "3 months ago"},
		{"400 days ago", now.Add(-400 * 24 * time.Hour), "1 year ago"},
		{"3 years ago", now.Add(-3 * 365 * 24 * time.Hour), "3 years ago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := humanizeTimeAgo(tt.instant)
			if !strings.Contains(got, tt.contains) {
				t.Errorf("humanizeTimeAgo(%v) = %q, want it to contain %q",
					tt.instant, got, tt.contains)
			}
		})
	}
}

func TestHumbleBundleDetail(t *testing.T) {
	tests := []struct {
		name string
		in   config.HumbleCredentials
		want string
	}{
		{
			name: "empty",
			in:   config.HumbleCredentials{},
			want: "no order keys, no session cookie",
		},
		{
			name: "one key, cookie present",
			in:   config.HumbleCredentials{OrderKeys: []string{"k1"}, SessionCookie: "cookie"},
			want: "1 order key, session cookie present",
		},
		{
			name: "many keys, cookie missing",
			in:   config.HumbleCredentials{OrderKeys: []string{"k1", "k2", "k3"}},
			want: "3 order keys, no session cookie",
		},
		{
			name: "cookie without keys",
			in:   config.HumbleCredentials{SessionCookie: "cookie"},
			want: "no order keys, session cookie present",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := humbleBundleDetail(tt.in); got != tt.want {
				t.Errorf("humbleBundleDetail = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCountLibraryBooks_missingDirReturnsZero(t *testing.T) {
	count, newest := countLibraryBooks(filepath.Join(t.TempDir(), "does-not-exist"))
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
	if !newest.IsZero() {
		t.Errorf("newest = %v, want zero time", newest)
	}
}

func TestCountLibraryBooks_emptyDir(t *testing.T) {
	count, newest := countLibraryBooks(t.TempDir())
	if count != 0 || !newest.IsZero() {
		t.Errorf("expected (0, zero), got (%d, %v)", count, newest)
	}
}

func TestCountLibraryBooks_mixedFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.epub", time.Now().Add(-3*24*time.Hour))
	writeFile(t, dir, "b.pdf", time.Now().Add(-1*time.Hour)) // newest book
	writeFile(t, dir, "c.mobi", time.Now().Add(-7*24*time.Hour))
	writeFile(t, dir, "notes.txt", time.Now()) // newer than any book but not counted
	writeFile(t, dir, "supplement.zip", time.Now())
	// Directories must be ignored (this is where the planned .grimoire/ sidecar dir will live).
	if err := os.Mkdir(filepath.Join(dir, ".grimoire"), 0o755); err != nil {
		t.Fatal(err)
	}

	count, newest := countLibraryBooks(dir)
	if count != 3 {
		t.Errorf("count = %d, want 3 (epub + pdf + mobi)", count)
	}
	// Newest book is b.pdf (1 hour ago), not notes.txt (just now), because txt is
	// excluded. We tolerate clock drift by checking the bucket, not the second.
	if got := humanizeTimeAgo(newest); got != "today" {
		t.Errorf("newest bucket = %q, want today", got)
	}
}

func TestCountLibraryBooks_extensionCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "screaming.EPUB", time.Now())
	writeFile(t, dir, "mixed.Pdf", time.Now())
	count, _ := countLibraryBooks(dir)
	if count != 2 {
		t.Errorf("count = %d, want 2 (uppercase extensions must be recognised)", count)
	}
}

// writeFile creates a file inside dir with the given modification time. Used by
// the inventory tests to seed a fake library state.
func writeFile(t *testing.T, dir, name string, mtime time.Time) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
}
