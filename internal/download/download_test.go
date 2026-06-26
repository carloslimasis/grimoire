package download

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWithRetry_succeedsFirstAttempt(t *testing.T) {
	defer withZeroDelay(t)()

	calls := 0
	attempts, err := WithRetry(context.Background(), func() error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 1 || calls != 1 {
		t.Fatalf("attempts=%d calls=%d, want both 1", attempts, calls)
	}
}

func TestWithRetry_succeedsAfterRetries(t *testing.T) {
	defer withZeroDelay(t)()

	calls := 0
	attempts, err := WithRetry(context.Background(), func() error {
		calls++
		if calls < 3 {
			return errors.New("transient")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 3 || calls != 3 {
		t.Fatalf("attempts=%d calls=%d, want both 3", attempts, calls)
	}
}

func TestWithRetry_exhausts(t *testing.T) {
	defer withZeroDelay(t)()

	wantErr := errors.New("always fails")
	attempts, err := WithRetry(context.Background(), func() error {
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("got err %v, want %v", err, wantErr)
	}
	if attempts != maxRetries {
		t.Fatalf("attempts=%d, want %d", attempts, maxRetries)
	}
}

func TestWithRetry_contextCancelled(t *testing.T) {
	// Use a real (small) delay so the cancel can fire while sleeping.
	original := retryDelay
	retryDelay = func(int) time.Duration { return 100 * time.Millisecond }
	defer func() { retryDelay = original }()

	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	go func() {
		// Cancel right after the first failed call has started sleeping.
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	_, err := WithRetry(ctx, func() error {
		calls++
		return errors.New("fail")
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got err %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Fatalf("calls=%d, want 1 (cancel should stop further attempts)", calls)
	}
}

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1024 * 1024, "1.0 MB"},
		{int64(1.5 * 1024 * 1024), "1.5 MB"},
		{1024 * 1024 * 1024, "1.0 GB"},
	}
	for _, tt := range tests {
		if got := formatBytes(tt.in); got != tt.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// withZeroDelay shrinks the retry backoff to zero for the duration of a test
// so retries don't add real wall-clock time.
func withZeroDelay(t *testing.T) func() {
	t.Helper()
	original := retryDelay
	retryDelay = func(int) time.Duration { return 0 }
	return func() { retryDelay = original }
}

func TestFile_happyPath(t *testing.T) {
	const body = "the quick brown fox jumps over the lazy dog"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "nested", "out.bin")
	if err := File(context.Background(), srv.URL, dest, srv.Client()); err != nil {
		t.Fatalf("File() error: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("reading dest: %v", err)
	}
	if string(got) != body {
		t.Errorf("content mismatch: got %q, want %q", got, body)
	}
	if _, err := os.Stat(dest + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file should have been renamed away, stat err=%v", err)
	}
}

func TestFile_largeBodyStreamed(t *testing.T) {
	// Verify io.Copy streams the entire body without truncation. 1 MiB of a
	// repeating pattern is enough to flush across multiple buffers without
	// slowing the test noticeably.
	const size = 1 << 20
	body := strings.Repeat("abcdefgh", size/8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "big.bin")
	if err := File(context.Background(), srv.URL, dest, srv.Client()); err != nil {
		t.Fatalf("File() error: %v", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() != int64(size) {
		t.Errorf("size = %d, want %d", info.Size(), size)
	}
}

func TestFile_zeroByteResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "empty.bin")
	if err := File(context.Background(), srv.URL, dest, srv.Client()); err != nil {
		t.Fatalf("File() error: %v", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() != 0 {
		t.Errorf("size = %d, want 0", info.Size())
	}
}

func TestFile_non200Status(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	dest := filepath.Join(dir, "wont-exist.bin")
	err := File(context.Background(), srv.URL, dest, srv.Client())
	if err == nil {
		t.Fatal("expected error for 403, got nil")
	}
	if !strings.Contains(err.Error(), "403") {
		t.Errorf("error %q should mention status code", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("dest must not exist on failure, stat err=%v", err)
	}
	if _, err := os.Stat(dest + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("tmp must not exist on failure, stat err=%v", err)
	}
}

func TestFile_partialDownloadMidStreamError(t *testing.T) {
	// Send a Content-Length header that promises more bytes than we deliver,
	// then close the connection mid-stream. io.Copy returns ErrUnexpectedEOF.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		// Hijack and abruptly close so the client sees a short read.
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			return
		}
		_ = conn.(*net.TCPConn).SetLinger(0)
		_ = conn.Close()
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	dest := filepath.Join(dir, "partial.bin")
	err := File(context.Background(), srv.URL, dest, srv.Client())
	if err == nil {
		t.Fatal("expected error for mid-stream close, got nil")
	}
	// Final file must not exist; temp file must be cleaned up by the deferred
	// os.Remove.
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("dest must not exist after mid-stream failure, stat err=%v", err)
	}
	if _, err := os.Stat(dest + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("tmp must be cleaned up, stat err=%v", err)
	}
}

func TestFile_invalidURL(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.bin")
	err := File(context.Background(), "http://%zz/not a url", dest, http.DefaultClient)
	if err == nil {
		t.Fatal("expected error for malformed URL")
	}
}

func TestFile_nilClientUsesDefault(t *testing.T) {
	// When the caller passes nil, File should fall back to http.DefaultClient
	// rather than panicking. We exercise the path with a real (loopback) server.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	dest := filepath.Join(t.TempDir(), "out.bin")
	if err := File(context.Background(), srv.URL, dest, nil); err != nil {
		t.Fatalf("File() with nil client: %v", err)
	}
}
