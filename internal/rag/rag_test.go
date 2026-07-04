package rag

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// fakeOllama serves both /api/embed and /api/generate so a whole index → ask
// pipeline can run with no real network. Embeddings are keyword counts over a
// fixed vocabulary; generation echoes a canned answer.
func fakeOllama(t *testing.T) *httptest.Server {
	t.Helper()
	vocab := []string{"retry", "backoff", "go"}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/embed":
			var req embedRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			vec := make([]float32, len(vocab))
			var nonZero bool
			for i, kw := range vocab {
				c := float32(strings.Count(strings.ToLower(req.Input), kw))
				vec[i] = c
				nonZero = nonZero || c > 0
			}
			if !nonZero {
				vec[0] = 1
			}
			_ = json.NewEncoder(w).Encode(embedResponse{Embeddings: [][]float32{vec}})
		case "/api/generate":
			_ = json.NewEncoder(w).Encode(generateResponse{Response: "Use exponential backoff. [Retry In Go — Chapter]"})
		default:
			http.NotFound(w, r)
		}
	}))
}

func newTestEngine(t *testing.T, lib string, srv *httptest.Server) *Engine {
	t.Helper()
	e, err := NewEngine(lib, EngineConfig{
		OllamaURL:  srv.URL,
		EmbedModel: "embed",
		GenModel:   "gen",
		IndexDir:   t.TempDir(),
		TopK:       3,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	return e
}

func TestEngineIndexSearchAsk(t *testing.T) {
	srv := fakeOllama(t)
	defer srv.Close()

	lib := t.TempDir()
	writeMiniEPUB(t, filepath.Join(lib, "manning"), "Retry_In_Go.epub", "retry with exponential backoff in go")

	engine := newTestEngine(t, lib, srv)
	ctx := context.Background()

	ix, err := engine.Indexer()
	if err != nil {
		t.Fatalf("Indexer: %v", err)
	}
	stats, err := ix.Run(ctx, "", Progress{})
	if err != nil {
		t.Fatalf("index Run: %v", err)
	}
	if stats.Indexed != 1 {
		t.Fatalf("want 1 indexed, got %+v", stats)
	}

	// Search: retrieval only.
	hits, err := engine.Search(ctx, "retry backoff")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) == 0 || hits[0].Book != "Retry In Go" {
		t.Fatalf("unexpected search hits: %+v", hits)
	}

	// Ask: retrieval + generation.
	ans, err := engine.Ask(ctx, "how do I retry in Go?")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if !strings.Contains(ans.Text, "exponential backoff") {
		t.Errorf("unexpected answer: %q", ans.Text)
	}
	if len(ans.Sources) == 0 {
		t.Error("expected sources in the answer")
	}
}

func TestEngineAskEmptyIndex(t *testing.T) {
	srv := fakeOllama(t)
	defer srv.Close()

	engine := newTestEngine(t, t.TempDir(), srv)
	if _, err := engine.Ask(context.Background(), "anything"); err == nil {
		t.Fatal("expected Ask to error on an empty index")
	}
}
