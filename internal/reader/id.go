package reader

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// errNotFound signals "no such book" to callers, deliberately indistinguishable
// from "path traversal attempt rejected" — resolvePath never reveals which
// case applies, so a handler always maps it to a plain 404.
var errNotFound = errors.New("book not found")

// resolvePath turns a book ID ("{platform-slug}/{filename}") into a
// filesystem path guaranteed to sit inside libraryDir. It is the single
// function every handler that touches the filesystem must go through — no
// other code in this package should build a book path itself.
//
// This matters more here than it does for the rest of the repo: .golangci.yml
// excludes gosec's G304 (file path from variable) repo-wide, on the grounds
// that grimoire's downloader only ever writes to paths it derives itself
// (XDG dirs, its own sanitized filenames) — never attacker-controlled input.
// The reader breaks that assumption: the {id} in every one of these paths
// comes straight from an HTTP request. Because G304 is excluded, gosec will
// not flag a mistake here — this function's own checks are the only defence.
//
// Defence is layered:
//  1. slug must be one of the fixed, known platform slugs.
//  2. filename must not itself contain "/" (a second "/" would mean someone
//     is trying to smuggle a ".." segment past the slug check) and must have
//     one of the readable extensions.
//  3. The joined path is resolved through EvalSymlinks (which also requires
//     the file to exist) and checked to still be inside the resolved
//     libraryDir — this catches a symlink inside the library directory that
//     points outside it, which a plain string-prefix check would miss.
func resolvePath(libraryDir, id string) (string, error) {
	slug, filename, ok := strings.Cut(id, "/")
	if !ok {
		return "", errNotFound
	}
	if !isKnownSlug(slug) {
		return "", errNotFound
	}
	if filename == "" || strings.Contains(filename, "/") {
		return "", errNotFound
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if _, ok := readableExtensions[ext]; !ok {
		return "", errNotFound
	}

	resolvedLibraryDir, err := filepath.EvalSymlinks(libraryDir)
	if err != nil {
		return "", errNotFound
	}
	candidate := filepath.Join(libraryDir, slug, filename)
	resolvedCandidate, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", errNotFound
	}

	if resolvedCandidate != resolvedLibraryDir &&
		!strings.HasPrefix(resolvedCandidate, resolvedLibraryDir+string(filepath.Separator)) {
		return "", errNotFound
	}
	return resolvedCandidate, nil
}

func isKnownSlug(slug string) bool {
	for _, s := range platformSlugs {
		if s == slug {
			return true
		}
	}
	return false
}

// bookIDForPath is the inverse of resolvePath's addressing scheme, used by
// Scan to build each Book's ID from what it found on disk.
func bookIDForPath(slug, filename string) string {
	return fmt.Sprintf("%s/%s", slug, filename)
}
