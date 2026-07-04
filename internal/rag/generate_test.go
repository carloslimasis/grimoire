package rag

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGeneratorCallsOllama(t *testing.T) {
	var got generateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(generateResponse{Response: "the answer"})
	}))
	defer srv.Close()

	g := NewGenerator(srv.URL, "llama3.2", srv.Client())
	out, err := g.Generate(context.Background(), "be terse", "why is the sky blue?")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if out != "the answer" {
		t.Errorf("unexpected answer %q", out)
	}
	if got.Model != "llama3.2" || got.System != "be terse" || got.Stream {
		t.Errorf("wrong request: %+v", got)
	}
	if got.Prompt != "why is the sky blue?" {
		t.Errorf("wrong prompt %q", got.Prompt)
	}
}

func TestGeneratorErrorsOnBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	g := NewGenerator(srv.URL, "m", srv.Client())
	if _, err := g.Generate(context.Background(), "", "hi"); err == nil {
		t.Fatal("expected error on non-200 status")
	}
}
