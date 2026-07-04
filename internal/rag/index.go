package rag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/carloslimasis/grimoire/internal/rag/extract"
)

// manifestName is the incremental-index bookkeeping file kept alongside the
// vector store. It records a cheap signature per indexed book so a re-run only
// re-extracts and re-embeds books that are new or changed — the same idea as a
// Sidecar, but for the index.
const manifestName = "manifest.json"

// bookExts are the file extensions treated as books during a library walk.
// PDF is listed so it is discovered now; extraction currently reports it
// unsupported (roadmap Phase 3) and the indexer skips it.
var bookExts = map[string]bool{".epub": true, ".pdf": true}

// Indexer builds and maintains the on-disk index from the Local Library.
type Indexer struct {
	store        *Store
	libraryDir   string
	manifestPath string
	sigs         map[string]string // book path → signature
}

// IndexStats summarises one indexing run.
type IndexStats struct {
	Indexed int // books newly indexed or re-indexed
	Skipped int // unchanged since last run, or an unsupported format
	Pruned  int // books gone from disk, removed from the index
	Failed  int
	Chunks  int // chunks added this run
}

// Progress receives per-book callbacks so the caller (cmd) can render output;
// internal/rag never imports the ui package. Any callback may be nil.
type Progress struct {
	OnIndex func(book string, chunks int)
	OnSkip  func(book string)
	OnFail  func(book string, err error)
}

// HasIndex reports whether an index has been built in indexDir. It is a cheap
// check (does the manifest exist) used by `grimoire doctor` to decide whether
// to health-check the local Ollama server.
func HasIndex(indexDir string) bool {
	_, err := os.Stat(filepath.Join(indexDir, manifestName))
	return err == nil
}

// NewIndexer opens the manifest that sits next to the vector store in indexDir.
func NewIndexer(store *Store, libraryDir, indexDir string) (*Indexer, error) {
	ix := &Indexer{
		store:        store,
		libraryDir:   libraryDir,
		manifestPath: filepath.Join(indexDir, manifestName),
		sigs:         map[string]string{},
	}
	if err := ix.loadManifest(); err != nil {
		return nil, err
	}
	return ix, nil
}

// Run indexes the library (or one platform when platformFilter is set),
// skipping unchanged books and pruning ones that have disappeared from disk.
func (ix *Indexer) Run(ctx context.Context, platformFilter string, prog Progress) (IndexStats, error) {
	root := ix.libraryDir
	if platformFilter != "" {
		root = filepath.Join(ix.libraryDir, platformFilter)
	}
	if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		return IndexStats{}, fmt.Errorf("library directory %s does not exist — run `grimoire sync` first", root)
	}

	var stats IndexStats
	seen := map[string]bool{}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// Skip the hidden .grimoire/ sidecar directories.
			if d.Name() == ".grimoire" {
				return filepath.SkipDir
			}
			return nil
		}
		if !bookExts[strings.ToLower(filepath.Ext(path))] {
			return nil
		}
		seen[path] = true

		sig, err := signature(path)
		if err != nil {
			return err
		}
		if ix.sigs[path] == sig {
			stats.Skipped++
			if prog.OnSkip != nil {
				prog.OnSkip(titleFromPath(path))
			}
			return nil
		}

		n, err := ix.indexBook(ctx, path)
		switch {
		case errors.Is(err, extract.ErrUnsupported):
			stats.Skipped++
			if prog.OnSkip != nil {
				prog.OnSkip(titleFromPath(path))
			}
		case err != nil:
			stats.Failed++
			if prog.OnFail != nil {
				prog.OnFail(titleFromPath(path), err)
			}
		default:
			ix.sigs[path] = sig
			stats.Indexed++
			stats.Chunks += n
			if prog.OnIndex != nil {
				prog.OnIndex(titleFromPath(path), n)
			}
			if err := ix.saveManifest(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return stats, err
	}

	stats.Pruned = ix.prune(ctx, root, seen)
	if err := ix.saveManifest(); err != nil {
		return stats, err
	}
	return stats, nil
}

// indexBook extracts, chunks, and (re)indexes a single book, replacing any
// previously indexed chunks for that path first so a changed book doesn't leave
// stale vectors behind.
func (ix *Indexer) indexBook(ctx context.Context, path string) (int, error) {
	sections, err := extract.File(path)
	if err != nil {
		return 0, err
	}
	chunks := splitSections(sections, titleFromPath(path), platformFromPath(ix.libraryDir, path))
	if err := ix.store.DeleteBook(ctx, path); err != nil {
		return 0, err
	}
	if err := ix.store.AddChunks(ctx, path, chunks); err != nil {
		return 0, err
	}
	return len(chunks), nil
}

// prune removes index entries for books that no longer exist on disk within the
// walked root. Books outside root (e.g. other platforms during a filtered run)
// are left untouched.
func (ix *Indexer) prune(ctx context.Context, root string, seen map[string]bool) int {
	pruned := 0
	for path := range ix.sigs {
		if seen[path] {
			continue
		}
		within, err := filepath.Rel(root, path)
		if err != nil || strings.HasPrefix(within, "..") {
			continue // outside the walked scope
		}
		if _, statErr := os.Stat(path); errors.Is(statErr, fs.ErrNotExist) {
			if delErr := ix.store.DeleteBook(ctx, path); delErr == nil {
				delete(ix.sigs, path)
				pruned++
			}
		}
	}
	return pruned
}

// signature is a cheap change token: file size and modification time. A changed
// download (new Edition) touches both, so this catches re-syncs without hashing
// whole ebooks.
func signature(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano()), nil
}

func (ix *Indexer) loadManifest() error {
	data, err := os.ReadFile(ix.manifestPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // fresh index
	}
	if err != nil {
		return fmt.Errorf("reading index manifest: %w", err)
	}
	var m struct {
		Books map[string]string `json:"books"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("parsing index manifest: %w", err)
	}
	if m.Books != nil {
		ix.sigs = m.Books
	}
	return nil
}

func (ix *Indexer) saveManifest() error {
	if err := os.MkdirAll(filepath.Dir(ix.manifestPath), 0o755); err != nil {
		return fmt.Errorf("creating index dir: %w", err)
	}
	data, err := json.MarshalIndent(struct {
		Books map[string]string `json:"books"`
	}{Books: ix.sigs}, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding index manifest: %w", err)
	}
	tmp := ix.manifestPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("writing index manifest: %w", err)
	}
	if err := os.Rename(tmp, ix.manifestPath); err != nil {
		return fmt.Errorf("finalizing index manifest: %w", err)
	}
	return nil
}

// titleFromPath derives a display title from a book's file name, reversing the
// underscore-for-space substitution that sync applies when saving files.
func titleFromPath(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	return strings.ReplaceAll(base, "_", " ")
}

// platformFromPath returns the platform directory a book lives under, i.e. the
// first path element below the library root.
func platformFromPath(libraryDir, path string) string {
	rel, err := filepath.Rel(libraryDir, path)
	if err != nil {
		return ""
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) >= 2 {
		return parts[0]
	}
	return ""
}
