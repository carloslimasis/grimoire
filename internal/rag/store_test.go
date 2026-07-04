package rag

import (
	"context"
	"strings"
	"testing"

	chromem "github.com/philippgille/chromem-go"
)

// keywordEmbed is a tiny deterministic embedder for tests: it projects text
// onto a fixed vocabulary by counting word occurrences. No network, fully
// reproducible, and enough structure to make similarity ordering predictable.
func keywordEmbed(vocab ...string) chromem.EmbeddingFunc {
	return func(_ context.Context, text string) ([]float32, error) {
		lower := strings.ToLower(text)
		vec := make([]float32, len(vocab))
		var nonZero bool
		for i, w := range vocab {
			c := float32(strings.Count(lower, w))
			vec[i] = c
			if c > 0 {
				nonZero = true
			}
		}
		if !nonZero {
			vec[0] = 1 // avoid a zero-norm vector
		}
		return vec, nil
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(t.TempDir(), keywordEmbed("apple", "banana", "cherry"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return s
}

func TestStoreAddQueryRanksBySimilarity(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	err := s.AddChunks(ctx, "fruit.epub", []Chunk{
		{Book: "Fruit", Platform: "manning", Chapter: "Apples", Text: "apple apple apple orchard"},
		{Book: "Fruit", Platform: "manning", Chapter: "Bananas", Text: "banana banana bunch"},
		{Book: "Fruit", Platform: "manning", Chapter: "Cherries", Text: "cherry cherry pie"},
	})
	if err != nil {
		t.Fatalf("AddChunks: %v", err)
	}
	if s.Count() != 3 {
		t.Fatalf("Count = %d, want 3", s.Count())
	}

	hits, err := s.Query(ctx, "apple apple", 3)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) == 0 || hits[0].Chapter != "Apples" {
		t.Fatalf("expected the apple chunk first, got %+v", hits)
	}
	if hits[0].Book != "Fruit" || hits[0].Platform != "manning" {
		t.Errorf("hit metadata not carried through: %+v", hits[0])
	}
}

func TestStoreQueryClampsTopK(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	_ = s.AddChunks(ctx, "b.epub", []Chunk{{Book: "B", Chapter: "c", Text: "apple"}})

	// Ask for more than exist — must clamp, not error.
	hits, err := s.Query(ctx, "apple", 10)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("want 1 hit, got %d", len(hits))
	}
}

func TestStoreQueryEmptyIndex(t *testing.T) {
	s := newTestStore(t)
	hits, err := s.Query(context.Background(), "anything", 5)
	if err != nil {
		t.Fatalf("Query on empty index: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("want no hits on empty index, got %d", len(hits))
	}
}

func TestStoreDeleteBookRemovesOnlyThatBook(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	_ = s.AddChunks(ctx, "a.epub", []Chunk{{Book: "A", Chapter: "c", Text: "apple"}})
	_ = s.AddChunks(ctx, "b.epub", []Chunk{{Book: "B", Chapter: "c", Text: "banana"}})
	if s.Count() != 2 {
		t.Fatalf("Count = %d, want 2", s.Count())
	}

	if err := s.DeleteBook(ctx, "a.epub"); err != nil {
		t.Fatalf("DeleteBook: %v", err)
	}
	if s.Count() != 1 {
		t.Fatalf("Count = %d after delete, want 1", s.Count())
	}
	hits, _ := s.Query(ctx, "banana", 5)
	if len(hits) != 1 || hits[0].Book != "B" {
		t.Fatalf("wrong survivor after delete: %+v", hits)
	}
}
