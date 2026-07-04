package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/carloslimasis/grimoire/internal/config"
)

// writeIndexManifest makes indexDir look like a built index by dropping the
// manifest file rag.HasIndex looks for.
func writeIndexManifest(t *testing.T, indexDir string) {
	t.Helper()
	if err := os.MkdirAll(indexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexDir, "manifest.json"), []byte(`{"books":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckOllamaSkipsWithoutIndex(t *testing.T) {
	cfg := &config.Config{RAG: config.RAGConfig{IndexDir: t.TempDir(), OllamaURL: "http://127.0.0.1:1"}}
	got := checkOllama(context.Background(), cfg)
	if got.Status != statusSkip {
		t.Fatalf("want SKIP without an index, got %v (%s)", got.Status, got.Message)
	}
}

func TestCheckOllamaOKWhenReachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("Ollama is running"))
	}))
	defer srv.Close()

	idx := t.TempDir()
	writeIndexManifest(t, idx)
	cfg := &config.Config{RAG: config.RAGConfig{IndexDir: idx, OllamaURL: srv.URL, EmbedModel: "nomic-embed-text"}}

	got := checkOllama(context.Background(), cfg)
	if got.Status != statusOK {
		t.Fatalf("want OK when reachable, got %v (%s)", got.Status, got.Message)
	}
}

func TestCheckOllamaWarnsWhenUnreachable(t *testing.T) {
	idx := t.TempDir()
	writeIndexManifest(t, idx)
	// Port 1 is not listening; the ping should fail and warn (never FAIL, so a
	// `doctor && sync` chain still proceeds).
	cfg := &config.Config{RAG: config.RAGConfig{IndexDir: idx, OllamaURL: "http://127.0.0.1:1", EmbedModel: "nomic-embed-text"}}

	got := checkOllama(context.Background(), cfg)
	if got.Status != statusWarn {
		t.Fatalf("want WARN when unreachable, got %v (%s)", got.Status, got.Message)
	}
}
