package reader

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// setupResolveLibrary builds a temp library dir with one real, readable book
// at "manning/Real_Book.epub", plus a "secret" file sitting *outside* the
// library dir entirely, and returns (libraryDir, secretFilePath).
func setupResolveLibrary(t *testing.T) (libraryDir, secretFile string) {
	t.Helper()
	root := t.TempDir()
	libraryDir = filepath.Join(root, "library")
	mustWriteFile(t, filepath.Join(libraryDir, "manning", "Real_Book.epub"), "epub-bytes")

	secretFile = filepath.Join(root, "secret.epub")
	if err := os.WriteFile(secretFile, []byte("outside the library"), 0o644); err != nil {
		t.Fatalf("writing secret file: %v", err)
	}
	return libraryDir, secretFile
}

func TestResolvePathValid(t *testing.T) {
	libraryDir, _ := setupResolveLibrary(t)

	got, err := resolvePath(libraryDir, "manning/Real_Book.epub")
	if err != nil {
		t.Fatalf("resolvePath on a valid ID returned an error: %v", err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(libraryDir, "manning", "Real_Book.epub"))
	if err != nil {
		t.Fatalf("EvalSymlinks on expected path: %v", err)
	}
	if got != want {
		t.Errorf("resolvePath = %q, want %q", got, want)
	}
}

// TestResolvePathRejects is the adversarial table: every case here must be
// rejected with errNotFound, never a resolved path.
func TestResolvePathRejects(t *testing.T) {
	libraryDir, _ := setupResolveLibrary(t)

	cases := map[string]string{
		"unknown slug":                    "not-a-real-platform/Real_Book.epub",
		"traversal attempt as the slug":   "../secret.epub",
		"traversal smuggled in filename":  "manning/../../secret.epub",
		"traversal deeper in filename":    "manning/../../../etc/passwd",
		"absolute path smuggled as id":    "manning//etc/passwd",
		"unknown extension":               "manning/Real_Book.txt",
		"no extension at all":             "manning/Real_Book",
		"empty filename":                  "manning/",
		"no slash at all":                 "manning",
		"file that doesn't exist":         "manning/Nonexistent_Book.epub",
		"platform dir traversal via mobi": "manning/../pragprog/Real_Book.mobi",
	}

	for name, id := range cases {
		t.Run(name, func(t *testing.T) {
			path, err := resolvePath(libraryDir, id)
			if err == nil {
				t.Fatalf("resolvePath(%q) = %q, nil — want rejection (errNotFound), got a resolved path", id, path)
			}
		})
	}
}

func TestResolvePathRejectsSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	libraryDir, secretFile := setupResolveLibrary(t)

	linkPath := filepath.Join(libraryDir, "manning", "Escape_Attempt.epub")
	if err := os.Symlink(secretFile, linkPath); err != nil {
		t.Skipf("could not create symlink in this environment: %v", err)
	}

	path, err := resolvePath(libraryDir, "manning/Escape_Attempt.epub")
	if err == nil {
		t.Fatalf("resolvePath followed a symlink escaping the library dir: got %q", path)
	}
}
