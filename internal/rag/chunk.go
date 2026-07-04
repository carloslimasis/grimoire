package rag

import (
	"strings"

	"github.com/carloslimasis/grimoire/internal/rag/extract"
)

// Chunk is one embeddable slice of a book, carrying enough metadata to cite it
// in an answer ("Title — Chapter").
type Chunk struct {
	Book     string
	Platform string
	Chapter  string
	Text     string
}

const (
	// chunkWords / overlapWords are a word-count approximation of a token
	// budget — good enough for retrieval without pulling in a tokenizer. The
	// overlap keeps a sentence that straddles a boundary retrievable from
	// either side.
	chunkWords   = 800
	overlapWords = 100
)

// splitSections turns extracted Sections into overlapping Chunks. Each Chunk
// inherits its Section's title as the Chapter label.
func splitSections(sections []extract.Section, book, platform string) []Chunk {
	var chunks []Chunk
	for _, s := range sections {
		words := strings.Fields(s.Text)
		if len(words) == 0 {
			continue
		}
		for start := 0; start < len(words); start += chunkWords - overlapWords {
			end := start + chunkWords
			if end > len(words) {
				end = len(words)
			}
			chunks = append(chunks, Chunk{
				Book:     book,
				Platform: platform,
				Chapter:  s.Title,
				Text:     strings.Join(words[start:end], " "),
			})
			if end == len(words) {
				break
			}
		}
	}
	return chunks
}
