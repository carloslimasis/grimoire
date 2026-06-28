package notify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSend_emptyChannelIsNoOp(t *testing.T) {
	s := New("")
	if s.Enabled() {
		t.Fatal("Enabled() = true for empty channel")
	}
	// Must not error and must not panic even with a cancelled context —
	// the no-op path doesn't touch the network at all.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Send(ctx, "anything", PriorityDefault); err != nil {
		t.Errorf("empty-channel Send returned %v, want nil", err)
	}
}

func TestSend_postsMessageWithTitleAndContentType(t *testing.T) {
	var gotBody, gotTitle, gotContentType, gotPriority string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		gotTitle = r.Header.Get("Title")
		gotContentType = r.Header.Get("Content-Type")
		gotPriority = r.Header.Get("Priority")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	s := New(srv.URL)
	if !s.Enabled() {
		t.Fatal("Enabled() = false for non-empty channel")
	}
	if err := s.Send(context.Background(), "grimoire sync: 11 downloaded", PriorityDefault); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotBody != "grimoire sync: 11 downloaded" {
		t.Errorf("body = %q, want %q", gotBody, "grimoire sync: 11 downloaded")
	}
	if gotTitle != "grimoire sync" {
		t.Errorf("Title = %q, want %q", gotTitle, "grimoire sync")
	}
	if !strings.HasPrefix(gotContentType, "text/plain") {
		t.Errorf("Content-Type = %q, want text/plain*", gotContentType)
	}
	// Default priority must NOT set the header (let ntfy.sh use its own default).
	if gotPriority != "" {
		t.Errorf("Priority = %q for default, want empty", gotPriority)
	}
}

func TestSend_lowPrioritySetsHeader(t *testing.T) {
	var gotPriority string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPriority = r.Header.Get("Priority")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	s := New(srv.URL)
	if err := s.Send(context.Background(), "no changes", PriorityLow); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotPriority != "low" {
		t.Errorf("Priority = %q, want \"low\"", gotPriority)
	}
}

func TestSend_500SurfacesActionable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	s := New(srv.URL)
	err := s.Send(context.Background(), "msg", PriorityDefault)
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("got %v, want error mentioning 500", err)
	}
}

func TestSend_emptyMessageRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("server must not be called for an empty message")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	s := New(srv.URL)
	err := s.Send(context.Background(), "", PriorityDefault)
	if err == nil || !strings.Contains(err.Error(), "empty message") {
		t.Errorf("got %v, want empty-message error", err)
	}
}

func TestNew_trimsWhitespace(t *testing.T) {
	s := New("   ")
	if s.Enabled() {
		t.Error("whitespace-only channel should be treated as empty")
	}
}
