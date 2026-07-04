// Package rag adds local, offline semantic search and question-answering over
// the downloaded Local Library. It extracts text from ebooks, splits it into
// Chunks, embeds them with a local model, stores the vectors in an on-disk
// index, and answers questions by retrieving the most relevant Chunks and
// (optionally) feeding them to a local LLM.
//
// All inference runs against a local Ollama server over HTTP, so nothing leaves
// the machine and no API keys are needed. The Ollama base URL is injected into
// the clients (not hardcoded) so tests can point them at an httptest server —
// no real network in tests, matching the rest of grimoire.
package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	chromem "github.com/philippgille/chromem-go"
)

// DefaultOllamaURL is where a stock Ollama install listens.
const DefaultOllamaURL = "http://localhost:11434"

// Embedder turns text into a vector using an Ollama embedding model
// (e.g. "nomic-embed-text") via the /api/embed endpoint.
type Embedder struct {
	baseURL string
	model   string
	client  *http.Client
}

// NewEmbedder builds an Embedder for the given Ollama server and model. The
// base URL is a parameter (not a package-level constant) so callers pass the
// configured value and tests pass an httptest URL.
func NewEmbedder(baseURL, model string, client *http.Client) *Embedder {
	if client == nil {
		client = http.DefaultClient
	}
	return &Embedder{baseURL: baseURL, model: model, client: client}
}

type embedRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

type embedResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
}

// Embed returns the vector for a single piece of text. It matches the
// chromem.EmbeddingFunc signature so it can be handed straight to a Collection.
func (e *Embedder) Embed(ctx context.Context, text string) ([]float32, error) {
	body, err := json.Marshal(embedRequest{Model: e.model, Input: text})
	if err != nil {
		return nil, fmt.Errorf("encoding embed request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/api/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling ollama embeddings: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama embeddings: unexpected status %d (is `ollama serve` running with model %q pulled?)", resp.StatusCode, e.model)
	}

	var out embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decoding embed response: %w", err)
	}
	if len(out.Embeddings) == 0 || len(out.Embeddings[0]) == 0 {
		return nil, fmt.Errorf("ollama returned no embedding for model %q", e.model)
	}
	return out.Embeddings[0], nil
}

// Func adapts the Embedder to chromem's EmbeddingFunc type.
func (e *Embedder) Func() chromem.EmbeddingFunc {
	return e.Embed
}
