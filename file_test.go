package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// getWith is getResponse with request headers, for range requests.
func getWith(t *testing.T, h http.Handler, target string, header map[string]string) response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{status: res.StatusCode, header: res.Header, body: body}
}

func TestFileHandlerServesOnlyTheNamedFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "report.html")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("<h1>one</h1>")
	h := newFileHandler(name)

	for _, target := range []string{"/", "/report.html"} {
		got := getResponse(t, h, target)
		if got.status != http.StatusOK {
			t.Errorf("%s status = %d, want 200", target, got.status)
		}
		if string(got.body) != "<h1>one</h1>" {
			t.Errorf("%s body = %q, want the file", target, got.body)
		}
		if ct := got.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("%s Content-Type = %q, want text/html", target, ct)
		}
	}
	for _, target := range []string{"/style.css", "/report.html/", "/.hidden", "/../report.html"} {
		if got := getResponse(t, h, target); got.status != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", target, got.status)
		}
	}

	write("<h1>two</h1>")
	if got := getResponse(t, h, "/"); string(got.body) != "<h1>two</h1>" {
		t.Errorf("after regeneration body = %q, want the new content", got.body)
	}

	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if got := getResponse(t, h, "/"); got.status != http.StatusNotFound {
		t.Errorf("removed file status = %d, want 404", got.status)
	}
}

func TestFileHandlerContentTypes(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"notes.md":     "text/plain",
		"report.weird": "text/plain",
		"page.html":    "text/html",
	}
	for name, want := range cases {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("<h1>bytes</h1>"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := getResponse(t, newFileHandler(path), "/")
		if ct := got.header.Get("Content-Type"); !strings.HasPrefix(ct, want) {
			t.Errorf("%s Content-Type = %q, want %s", name, ct, want)
		}
	}
}

func TestFileHandlerRange(t *testing.T) {
	name := filepath.Join(t.TempDir(), "data.txt")
	if err := os.WriteFile(name, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := getWith(t, newFileHandler(name), "/", map[string]string{"Range": "bytes=2-5"})
	if got.status != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", got.status)
	}
	if string(got.body) != "2345" {
		t.Errorf("body = %q, want 2345", got.body)
	}
	if cr := got.header.Get("Content-Range"); cr != "bytes 2-5/10" {
		t.Errorf("Content-Range = %q, want bytes 2-5/10", cr)
	}
}

func TestFileHandlerNameWithSpace(t *testing.T) {
	name := filepath.Join(t.TempDir(), "a b.html")
	if err := os.WriteFile(name, []byte("page"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := getResponse(t, newFileHandler(name), "/a%20b.html")
	if got.status != http.StatusOK || string(got.body) != "page" {
		t.Errorf("escaped name = %d %q, want the page", got.status, got.body)
	}
}
