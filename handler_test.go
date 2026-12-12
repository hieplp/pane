package main

import (
	"bytes"
	"io"
	"io/fs"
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

type response struct {
	status int
	header http.Header
	body   []byte
}

func getResponse(t *testing.T, h http.Handler, target string) response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	res := rec.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{status: res.StatusCode, header: res.Header, body: body}
}

// openRoot opens dir as the served root and closes it when the test ends.
func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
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

	return newHandler(openRoot(t, dir))
}

func TestBoundaryCollapsesProbes(t *testing.T) {
	h := newTestHandler(t)

	missing := getResponse(t, h, "/does-not-exist")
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
			got := getResponse(t, h, target)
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
		got := getResponse(t, h, c.dir)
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
			got := getResponse(t, h, "http://pane.test"+c.dir+m[1])
			if got.status == http.StatusMovedPermanently {
				// A symlinked directory is listed without a trailing slash.
				got = getResponse(t, h, "http://pane.test"+c.dir+got.header.Get("Location"))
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
	h := newHandler(openRoot(t, dir))

	if body := getResponse(t, h, "/").body; !bytes.Contains(body, []byte("readable.txt")) || bytes.Contains(body, []byte("unreadable.txt")) {
		t.Errorf("listing = %s, want readable.txt but not unreadable.txt", body)
	}
	if got := getResponse(t, h, "/unreadable.txt"); got.status != http.StatusNotFound {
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
		got := getResponse(t, h, c.target)
		if got.status != http.StatusOK {
			t.Errorf("%s status = %d, want 200", c.target, got.status)
			continue
		}
		if !strings.Contains(string(got.body), c.want) {
			t.Errorf("%s body = %q, want it to contain %q", c.target, got.body, c.want)
		}
	}
}

// TestDotDotCannotReachRealContent pins traversal rejection against content
// that exists: an outside file sharing the root's parent is probed by every
// dotdot shape, and only in-root names may ever come back. net/http cleans
// "/../unit.txt" to "/unit.txt" before the adapter, so the clamp is proven
// rather than the path merely being absent.
func TestDotDotCannotReachRealContent(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unit.txt"), []byte("inside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "outside.txt"), []byte("OUTSIDE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHandler(openRoot(t, dir))
	if got := getResponse(t, h, "/unit.txt"); got.status != http.StatusOK {
		t.Fatalf("/unit.txt status = %d, want 200", got.status)
	}
	for _, target := range []string{"/../outside.txt", "/../../outside.txt", "/%2e%2e/outside.txt", "/..%2foutside.txt"} {
		got := getResponse(t, h, target)
		if got.status != http.StatusNotFound || bytes.Contains(got.body, []byte("OUTSIDE")) {
			t.Errorf("%s = %d %q, want 404 without outside content", target, got.status, got.body)
		}
	}
	if got := getResponse(t, h, "/../unit.txt"); got.status != http.StatusOK || !bytes.Contains(got.body, []byte("inside")) {
		t.Errorf("/../unit.txt = %d %q, want the in-root unit.txt: net/http clamps dotdot", got.status, got.body)
	}
}

// TestAbsoluteInsideSymlinkIsLimit records the one escape the OS handle cannot
// collapse: an absolute symlink target is refused even when it points inside
// the served root. It must still answer like a missing file.
func TestAbsoluteInsideSymlinkIsLimit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "hello.txt"), filepath.Join(dir, "abs-link")); err != nil {
		t.Fatal(err)
	}
	h := newHandler(openRoot(t, dir))
	if got := getResponse(t, h, "/abs-link"); got.status != http.StatusNotFound {
		t.Errorf("/abs-link status = %d, want 404: os.Root refuses absolute targets", got.status)
	}
	if body := string(getResponse(t, h, "/").body); strings.Contains(body, "abs-link") {
		t.Errorf("listing names abs-link, which cannot load:\n%s", body)
	}
}

// TestReadDirHonoursContract keeps the adapter's ReadDir legal for callers that
// read a directory in chunks: an empty slice must come with a non-nil error.
func TestReadDirHonoursContract(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{".a", ".b", ".c"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := boundaryFS{openRoot(t, dir)}.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	df, ok := f.(fs.ReadDirFile)
	if !ok {
		t.Fatalf("Open(.) = %T, want an fs.ReadDirFile", f)
	}
	entries, err := df.ReadDir(1)
	if len(entries) != 0 || err == nil {
		t.Errorf("ReadDir(1) with only hidden entries = (%d entries, %v), want (0, non-nil error)", len(entries), err)
	}

	// A chunk that filters to empty mid-directory must not end the walk: the
	// visible entry after the hidden ones still has to come back.
	mixed := t.TempDir()
	for _, name := range []string{"visible.txt", ".x", ".y", ".z"} {
		if err := os.WriteFile(filepath.Join(mixed, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mf, err := boundaryFS{openRoot(t, mixed)}.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mf.Close() }()
	dirfile, ok := mf.(fs.ReadDirFile)
	if !ok {
		t.Fatalf("Open(.) = %T, want an fs.ReadDirFile", mf)
	}
	var names []string
	for {
		entries, err := dirfile.ReadDir(1)
		for _, e := range entries {
			names = append(names, e.Name())
		}
		if err != nil {
			break
		}
	}
	if len(names) != 1 || names[0] != "visible.txt" {
		t.Errorf("chunked ReadDir(1) past hidden entries = %v, want [visible.txt]", names)
	}
}

// TestListingOmitsNamesThatCannotLoad covers a dirent name that is not a valid
// fs path: the file exists but its own URL is a 404, so the listing must not
// name it.
func TestListingOmitsNamesThatCannotLoad(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad\xffname.txt"), []byte("x"), 0o644); err != nil {
		t.Skip("this filesystem rejects invalid UTF-8 names:", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fine.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := getResponse(t, newHandler(openRoot(t, dir)), "/").body
	if !bytes.Contains(body, []byte("fine.txt")) {
		t.Errorf("listing does not name fine.txt:\n%s", body)
	}
	if bytes.Contains(body, []byte("name.txt")) {
		t.Errorf("listing names a file whose own page 404s:\n%s", body)
	}
}
