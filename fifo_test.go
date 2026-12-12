//go:build unix

package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestFIFODoesNotHangRequest keeps a non-regular entry from holding a request:
// open(2) on a FIFO waits for a writer, so the handler must never get that far.
func TestFIFODoesNotHangRequest(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Skip("mkfifo unavailable:", err)
	}
	h := newHandler(openRoot(t, dir))

	done := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pipe", nil))
		done <- rec.Code
	}()
	select {
	case code := <-done:
		if code != http.StatusNotFound {
			t.Errorf("GET /pipe = %d, want 404", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("GET /pipe still blocked: a FIFO must not hold the request")
	}
}
