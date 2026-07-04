package rag

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"

	chromem "github.com/philippgille/chromem-go"
)

// collectionName is the single chromem collection holding every book's chunks.
const collectionName = "grimoire"

// embedConcurrency bounds parallel embedding requests to Ollama during
// indexing. A few in flight speeds indexing without overwhelming a local
// server.
const embedConcurrency = 4

// Store is a thin wrapper over a persistent chromem-go collection: it embeds
// and stores Chunks and answers nearest-neighbour queries. It persists to
// indexDir on every mutation, so the index survives across runs.
type Store struct {
	db   *chromem.DB
	coll *chromem.Collection
}

// Hit is one retrieved Chunk with its cosine similarity to the query.
type Hit struct {
	Book     string
	Platform string
	Chapter  string
	Text     string
	Score    float32
}

// OpenStore opens (or creates) the on-disk index in indexDir, wiring the
// collection to embed with embedFn. The same embedding function must be used
// for indexing and querying so vectors are comparable.
func OpenStore(indexDir string, embedFn chromem.EmbeddingFunc) (*Store, error) {
	db, err := chromem.NewPersistentDB(indexDir, false)
	if err != nil {
		return nil, fmt.Errorf("opening index: %w", err)
	}
	coll, err := db.GetOrCreateCollection(collectionName, nil, embedFn)
	if err != nil {
		return nil, fmt.Errorf("opening collection: %w", err)
	}
	return &Store{db: db, coll: coll}, nil
}

// AddChunks embeds and stores every Chunk of one book. Each Chunk records its
// source path so DeleteBook can later remove exactly this book's chunks.
func (s *Store) AddChunks(ctx context.Context, bookPath string, chunks []Chunk) error {
	if len(chunks) == 0 {
		return nil
	}
	docs := make([]chromem.Document, len(chunks))
	for i, c := range chunks {
		docs[i] = chromem.Document{
			ID: chunkID(bookPath, i),
			Metadata: map[string]string{
				"book":      c.Book,
				"platform":  c.Platform,
				"chapter":   c.Chapter,
				"book_path": bookPath,
			},
			Content: c.Text,
		}
	}
	if err := s.coll.AddDocuments(ctx, docs, embedConcurrency); err != nil {
		return fmt.Errorf("indexing chunks: %w", err)
	}
	return nil
}

// DeleteBook removes every chunk belonging to bookPath, matched by the
// book_path metadata written in AddChunks. Removing a book that isn't present
// is a no-op.
func (s *Store) DeleteBook(ctx context.Context, bookPath string) error {
	if s.coll.Count() == 0 {
		return nil
	}
	if err := s.coll.Delete(ctx, map[string]string{"book_path": bookPath}, nil); err != nil {
		return fmt.Errorf("removing stale chunks: %w", err)
	}
	return nil
}

// Query embeds the text and returns up to topK most similar Chunks, best
// first. topK is clamped to the number of indexed chunks (chromem errors if
// asked for more than it holds); an empty index yields no hits.
func (s *Store) Query(ctx context.Context, query string, topK int) ([]Hit, error) {
	n := s.coll.Count()
	if n == 0 {
		return nil, nil
	}
	if topK > n {
		topK = n
	}
	results, err := s.coll.Query(ctx, query, topK, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("querying index: %w", err)
	}
	hits := make([]Hit, len(results))
	for i, r := range results {
		hits[i] = Hit{
			Book:     r.Metadata["book"],
			Platform: r.Metadata["platform"],
			Chapter:  r.Metadata["chapter"],
			Text:     r.Content,
			Score:    r.Similarity,
		}
	}
	return hits, nil
}

// Count reports how many chunks are indexed.
func (s *Store) Count() int { return s.coll.Count() }

// chunkID builds a stable, unique document ID from a book path and chunk index.
func chunkID(bookPath string, i int) string {
	sum := sha1.Sum([]byte(bookPath))
	return fmt.Sprintf("%s-%d", hex.EncodeToString(sum[:]), i)
}
