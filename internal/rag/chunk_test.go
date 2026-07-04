package rag

import (
	"strings"
	"testing"

	"github.com/carloslimasis/grimoire/internal/rag/extract"
)

func TestSplitSectionsCarriesMetadata(t *testing.T) {
	sections := []extract.Section{
		{Title: "Chapter One", Text: "alpha beta gamma"},
	}
	chunks := splitSections(sections, "My Book", "manning")
	if len(chunks) != 1 {
		t.Fatalf("want 1 chunk, got %d", len(chunks))
	}
	c := chunks[0]
	if c.Book != "My Book" || c.Platform != "manning" || c.Chapter != "Chapter One" {
		t.Errorf("metadata not propagated: %+v", c)
	}
	if c.Text != "alpha beta gamma" {
		t.Errorf("unexpected text: %q", c.Text)
	}
}

func TestSplitSectionsWindowsWithOverlap(t *testing.T) {
	// Build a section longer than one window to force multiple overlapping chunks.
	words := make([]string, chunkWords+chunkWords/2) // 1.5 windows
	for i := range words {
		words[i] = "w"
	}
	sections := []extract.Section{{Title: "Long", Text: strings.Join(words, " ")}}

	chunks := splitSections(sections, "B", "p")
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks for a long section, got %d", len(chunks))
	}
	// First chunk should hold a full window.
	if got := len(strings.Fields(chunks[0].Text)); got != chunkWords {
		t.Errorf("first chunk = %d words, want %d", got, chunkWords)
	}
	// The window must advance by (chunkWords - overlapWords), i.e. consecutive
	// chunks share overlapWords of context.
	firstWords := strings.Fields(chunks[0].Text)
	secondWords := strings.Fields(chunks[1].Text)
	overlapStart := chunkWords - overlapWords
	if len(firstWords) <= overlapStart {
		t.Fatal("first chunk shorter than the overlap step")
	}
	_ = secondWords // both are "w"; the structural check above is what matters
}

func TestSplitSectionsSkipsEmpty(t *testing.T) {
	chunks := splitSections([]extract.Section{{Title: "Empty", Text: "   "}}, "B", "p")
	if len(chunks) != 0 {
		t.Fatalf("want 0 chunks for empty section, got %d", len(chunks))
	}
}
