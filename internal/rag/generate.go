package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Generator produces an answer from a prompt using an Ollama chat/completion
// model (e.g. "llama3.2") via the /api/generate endpoint. Streaming is
// disabled: grimoire prints the whole answer at once, so a single response is
// simpler than assembling a token stream.
type Generator struct {
	baseURL string
	model   string
	client  *http.Client
}

// NewGenerator builds a Generator for the given Ollama server and model.
func NewGenerator(baseURL, model string, client *http.Client) *Generator {
	if client == nil {
		client = http.DefaultClient
	}
	return &Generator{baseURL: baseURL, model: model, client: client}
}

type generateRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	System string `json:"system,omitempty"`
	Stream bool   `json:"stream"`
}

type generateResponse struct {
	Response string `json:"response"`
}

// Generate returns the model's completion for prompt, steered by an optional
// system instruction.
func (g *Generator) Generate(ctx context.Context, system, prompt string) (string, error) {
	body, err := json.Marshal(generateRequest{Model: g.model, Prompt: prompt, System: system, Stream: false})
	if err != nil {
		return "", fmt.Errorf("encoding generate request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("calling ollama generate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama generate: unexpected status %d (is `ollama serve` running with model %q pulled?)", resp.StatusCode, g.model)
	}

	var out generateResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decoding generate response: %w", err)
	}
	return out.Response, nil
}
