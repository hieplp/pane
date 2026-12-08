package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

type result struct {
	status int
	header http.Header
	body   []byte
}

func get(t *testing.T, h http.Handler, target string) result {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	res := rec.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return result{status: res.StatusCode, header: res.Header, body: body}
}

// newTestHandler builds a served root with hidden entries, an escape, an
// inside symlink and odd names, and returns the handler under test.
func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	dir, outside := t.TempDir(), t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	symlink := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	write(filepath.Join(dir, ".env"), "SECRET=1\n")
	write(filepath.Join(dir, ".git", "config"), "[core]\n")
	write(filepath.Join(dir, "visible.txt"), "visible\n")
	write(filepath.Join(dir, "odd name #?.txt"), "odd\n")
	write(filepath.Join(dir, "dir", "inside.txt"), "inside\n")
	write(filepath.Join(dir, "dir", ".hidden"), "hidden\n")
	write(filepath.Join(dir, "real", "hello.txt"), "hello\n")
	write(filepath.Join(outside, "secret.txt"), "outside\n")
	symlink(outside, "escape")
	symlink("real", "link")
	symlink(filepath.Join("real", "hello.txt"), "hello-link.txt")

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return newHandler(root)
}

func TestBoundaryCollapsesProbes(t *testing.T) {
	h := newTestHandler(t)

	missing := get(t, h, "/does-not-exist")
	if missing.status != http.StatusNotFound {
		t.Fatalf("nonexistent path status = %d, want 404", missing.status)
	}

	probes := []string{
		"/.env",
		"/%2eenv",
		"/.git/config",
		"/escape",
		"/escape/secret.txt",
		"/../etc/passwd",
	}
	for _, target := range probes {
		t.Run(target, func(t *testing.T) {
			got := get(t, h, target)
			if got.status != http.StatusNotFound {
				t.Errorf("status = %d, want 404", got.status)
			}
			if !reflect.DeepEqual(got.header, missing.header) {
				t.Errorf("headers = %v, want %v", got.header, missing.header)
			}
			if !bytes.Equal(got.body, missing.body) {
				t.Errorf("body = %q, want %q", got.body, missing.body)
			}
		})
	}
}

func TestListingOmitsHidden(t *testing.T) {
	h := newTestHandler(t)
	cases := []struct {
		dir     string
		want    []string
		notWant []string
	}{
		{
			dir:     "/",
			want:    []string{"visible.txt", "dir/", "link", "odd name #?.txt"},
			notWant: []string{".env", ".git", "escape"},
		},
		{
			dir:     "/dir/",
			want:    []string{"inside.txt"},
			notWant: []string{".hidden"},
		},
	}
	href := regexp.MustCompile(`href="([^"]*)"`)
	for _, c := range cases {
		got := get(t, h, c.dir)
		if got.status != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", c.dir, got.status)
		}
		body := string(got.body)
		for _, name := range c.want {
			if !strings.Contains(body, name) {
				t.Errorf("%s listing does not name %q:\n%s", c.dir, name, body)
			}
		}
		for _, name := range c.notWant {
			if strings.Contains(body, name) {
				t.Errorf("%s listing names hidden entry %q:\n%s", c.dir, name, body)
			}
		}
		for _, m := range href.FindAllStringSubmatch(body, -1) {
			got := get(t, h, "http://pane.test"+c.dir+m[1])
			if got.status == http.StatusMovedPermanently {
				// A symlinked directory is listed without a trailing slash.
				got = get(t, h, "http://pane.test"+c.dir+got.header.Get("Location"))
			}
			if got.status != http.StatusOK {
				t.Errorf("%s listing link %q: status = %d, want 200", c.dir, m[1], got.status)
			}
		}
	}
}

func TestListingOmitsUnreadableEntries(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod does not make a file unreadable for this user")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "readable.txt"), []byte("readable\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unreadable.txt"), []byte("unreadable\n"), 0o200); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	h := newHandler(root)

	if body := get(t, h, "/").body; !bytes.Contains(body, []byte("readable.txt")) || bytes.Contains(body, []byte("unreadable.txt")) {
		t.Errorf("listing = %s, want readable.txt but not unreadable.txt", body)
	}
	if got := get(t, h, "/unreadable.txt"); got.status != http.StatusNotFound {
		t.Errorf("unreadable file status = %d, want 404", got.status)
	}
}

func TestSymlinksInsideServedRootResolve(t *testing.T) {
	h := newTestHandler(t)
	cases := []struct{ target, want string }{
		{"/link/hello.txt", "hello\n"},
		{"/link/", "hello.txt"},
		{"/hello-link.txt", "hello\n"},
	}
	for _, c := range cases {
		got := get(t, h, c.target)
		if got.status != http.StatusOK {
			t.Errorf("%s status = %d, want 200", c.target, got.status)
			continue
		}
		if !strings.Contains(string(got.body), c.want) {
			t.Errorf("%s body = %q, want it to contain %q", c.target, got.body, c.want)
		}
	}
}
