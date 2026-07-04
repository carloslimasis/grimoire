package rag

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// EngineConfig configures an Engine. It mirrors the [rag] block of grimoire's
// config, plus an optional HTTP client (tests inject one pointed at httptest).
type EngineConfig struct {
	OllamaURL  string
	EmbedModel string
	GenModel   string
	IndexDir   string
	TopK       int
	HTTPClient *http.Client
}

// Engine is the entry point for search and question-answering. It owns the
// vector store and the generation client; both talk to the same local Ollama
// server.
type Engine struct {
	store      *Store
	gen        *Generator
	libraryDir string
	indexDir   string
	topK       int
}

// Answer is the result of Ask: the generated text plus the Chunks it was
// grounded in, so the caller can print sources.
type Answer struct {
	Text    string
	Sources []Hit
}

// NewEngine wires an Embedder, vector Store, and Generator from config. It
// opens (or creates) the on-disk index in IndexDir.
func NewEngine(libraryDir string, cfg EngineConfig) (*Engine, error) {
	embed := NewEmbedder(cfg.OllamaURL, cfg.EmbedModel, cfg.HTTPClient)
	store, err := OpenStore(cfg.IndexDir, embed.Func())
	if err != nil {
		return nil, err
	}
	topK := cfg.TopK
	if topK <= 0 {
		topK = 6
	}
	return &Engine{
		store:      store,
		gen:        NewGenerator(cfg.OllamaURL, cfg.GenModel, cfg.HTTPClient),
		libraryDir: libraryDir,
		indexDir:   cfg.IndexDir,
		topK:       topK,
	}, nil
}

// Indexer returns an Indexer sharing this Engine's store and index location.
func (e *Engine) Indexer() (*Indexer, error) {
	return NewIndexer(e.store, e.libraryDir, e.indexDir)
}

// Count reports how many chunks are indexed (0 means "run index first").
func (e *Engine) Count() int { return e.store.Count() }

// Search returns the Chunks most relevant to query, best first. No LLM is
// involved — this is pure retrieval, fully offline.
func (e *Engine) Search(ctx context.Context, query string) ([]Hit, error) {
	return e.store.Query(ctx, query, e.topK)
}

// systemPrompt steers the local model to answer strictly from the retrieved
// excerpts and to cite them, so answers stay grounded in the user's library.
const systemPrompt = "You are a helpful assistant answering questions about the user's ebook library. " +
	"Answer using ONLY the provided excerpts. Cite the books you draw on inline as [Book — Chapter]. " +
	"If the excerpts do not contain the answer, say so plainly instead of guessing."

// Ask retrieves the most relevant Chunks and asks the local LLM to answer from
// them, returning the answer together with its sources. It errors if nothing
// has been indexed yet.
func (e *Engine) Ask(ctx context.Context, query string) (Answer, error) {
	if e.store.Count() == 0 {
		return Answer{}, fmt.Errorf("index is empty — run `grimoire index` first")
	}
	hits, err := e.Search(ctx, query)
	if err != nil {
		return Answer{}, err
	}

	var b strings.Builder
	b.WriteString("Excerpts from the library:\n\n")
	for _, h := range hits {
		fmt.Fprintf(&b, "[%s — %s]\n%s\n\n", h.Book, h.Chapter, h.Text)
	}
	fmt.Fprintf(&b, "Question: %s", query)

	text, err := e.gen.Generate(ctx, systemPrompt, b.String())
	if err != nil {
		return Answer{}, err
	}
	return Answer{Text: strings.TrimSpace(text), Sources: hits}, nil
}
