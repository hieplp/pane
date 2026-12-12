package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlainTextName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"notes.md", true},
		{"NOTES.MD", true},
		{"report.weird", true},
		{"README", true},
		{"page.html", false},
		{"style.css", false},
	}
	for _, c := range cases {
		if got := plainTextName(c.name); got != c.want {
			t.Errorf("plainTextName(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestServeStopsOnContext drives the serve lifecycle through its interface: a
// real listener, a cancelled context, and the output block. No process signal
// is involved.
func TestServeStopsOnContext(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tgt, err := resolveTarget(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tgt.close() }()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out strings.Builder
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, tgt, &out) }()

	url := "http://" + ln.Addr().String() + "/hello.txt"
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(5 * time.Second)
	for {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err == nil {
			body, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				t.Fatal(readErr)
			}
			if resp.StatusCode == http.StatusOK && string(body) == "hello\n" {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never served %s: %v", url, err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("serve did not return after cancellation")
	}
	if !strings.Contains(out.String(), "pane is running") {
		t.Errorf("output = %q, want the running block", out.String())
	}

	closed := &http.Client{
		Timeout:   200 * time.Millisecond,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := closed.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Error("server still answers after shutdown")
	}
}
