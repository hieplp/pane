package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newMockFixture builds two pages that load JSON and JavaScript by relative
// URL, plus a nested page and a hidden file, and returns a handler for both.
func newMockFixture(t *testing.T) http.Handler {
	t.Helper()
	base := t.TempDir()
	write := func(dir, name, content string) {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	alpha := filepath.Join(base, "alpha")
	beta := filepath.Join(base, "beta")
	write(alpha, "index.html", "<p>alpha page</p><script src=\"app.js\"></script>")
	write(alpha, "app.js", "console.log('alpha');\n")
	write(alpha, "data.json", `{"alpha":1}`)
	write(alpha, "sub/page.html", "<p>nested</p>")
	write(alpha, ".secret", "hidden\n")
	write(beta, "index.html", "<p>beta page</p>")
	write(beta, "data.json", `{"beta":2}`)

	tgt, err := resolveMock([]string{alpha, beta})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tgt.close() })
	return tgt.handler()
}

func TestMockServesEachFolderUnderItsName(t *testing.T) {
	h := newMockFixture(t)
	cases := []struct {
		target, body, ctype string
	}{
		{"/alpha/", "alpha page", "text/html"},
		{"/alpha/data.json", `{"alpha":1}`, "application/json"},
		{"/alpha/app.js", "console.log('alpha');", "text/javascript"},
		{"/alpha/sub/page.html", "<p>nested</p>", "text/html"},
		{"/beta/", "beta page", "text/html"},
		{"/beta/data.json", `{"beta":2}`, "application/json"},
	}
	for _, c := range cases {
		got := getResponse(t, h, c.target)
		if got.status != http.StatusOK {
			t.Errorf("%s status = %d, want 200", c.target, got.status)
			continue
		}
		if !strings.Contains(string(got.body), c.body) {
			t.Errorf("%s body = %q, want it to contain %q", c.target, got.body, c.body)
		}
		if ct := got.header.Get("Content-Type"); !strings.HasPrefix(ct, c.ctype) {
			t.Errorf("%s Content-Type = %q, want %s", c.target, ct, c.ctype)
		}
	}
}

func TestMockRootIndexListsMounts(t *testing.T) {
	h := newMockFixture(t)
	got := getResponse(t, h, "/")
	if got.status != http.StatusOK {
		t.Fatalf("/ status = %d, want 200", got.status)
	}
	if ct := got.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("/ Content-Type = %q, want text/html", ct)
	}
	for _, want := range []string{`href="/alpha/"`, `href="/beta/"`} {
		if !strings.Contains(string(got.body), want) {
			t.Errorf("/ body %q does not contain %q", got.body, want)
		}
	}
}

func TestMockMountRedirectsToTrailingSlash(t *testing.T) {
	h := newMockFixture(t)
	got := getResponse(t, h, "/alpha")
	if got.status != http.StatusMovedPermanently {
		t.Fatalf("/alpha status = %d, want 301", got.status)
	}
	if loc := got.header.Get("Location"); loc != "/alpha/" {
		t.Errorf("/alpha Location = %q, want /alpha/", loc)
	}
	if followed := getResponse(t, h, "/alpha/"); followed.status != http.StatusOK {
		t.Errorf("/alpha/ status = %d, want 200", followed.status)
	}
	if got := getResponse(t, h, "/alpha?state=open"); got.header.Get("Location") != "/alpha/?state=open" {
		t.Errorf("/alpha?state=open Location = %q, want /alpha/?state=open", got.header.Get("Location"))
	}
}

func TestMockUnknownPathsAre404(t *testing.T) {
	h := newMockFixture(t)
	for _, target := range []string{"/missing/", "/alphax/", "/alpha/.secret", "/alpha/../beta/"} {
		if got := getResponse(t, h, target); got.status != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", target, got.status)
		}
	}
}

func TestMockIndexEscapesMountNames(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a&b")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>amp</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	tgt, err := resolveMock([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tgt.close() }()

	h := tgt.handler()
	if body := string(getResponse(t, h, "/").body); !strings.Contains(body, `href="/a&amp;b/"`) {
		t.Errorf("index = %q, want the escaped mount link", body)
	}
	if got := getResponse(t, h, "/a&b/"); got.status != http.StatusOK || !strings.Contains(string(got.body), "amp") {
		t.Errorf("/a&b/ = %d %q, want the mounted page", got.status, got.body)
	}
}

// TestMockIndexHTMLRedirectsInsideMount pins that /index.html redirects to the
// mount root, not the mock root: relative asset URLs depend on it.
func TestMockIndexHTMLRedirectsInsideMount(t *testing.T) {
	h := newMockFixture(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/alpha/index.html", nil))
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("GET /alpha/index.html = %d, want 301", rec.Code)
	}
	base, err := url.Parse("/alpha/index.html")
	if err != nil {
		t.Fatal(err)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("Location %q: %v", rec.Header().Get("Location"), err)
	}
	if got := base.ResolveReference(loc).Path; got != "/alpha/" {
		t.Errorf("Location resolves to %q, want /alpha/", got)
	}
	if page := getResponse(t, h, "/alpha/"); page.status != http.StatusOK || !strings.Contains(string(page.body), "alpha page") {
		t.Errorf("/alpha/ = %d %q, want the mount index", page.status, page.body)
	}
}

func TestResolveMockRejectsBadMounts(t *testing.T) {
	base := t.TempDir()
	alpha := filepath.Join(base, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(base, "page.html")
	if err := os.WriteFile(file, []byte("<p>x</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	hiddenDir := filepath.Join(base, ".hidden")
	if err := os.Mkdir(hiddenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dup := filepath.Join(t.TempDir(), "alpha")
	if err := os.Mkdir(dup, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		paths []string
		want  string
	}{
		{"none", nil, "at least one"},
		{"missing", []string{filepath.Join(base, "nope")}, "nope"},
		{"file", []string{file}, "not a directory"},
		{"hidden", []string{hiddenDir}, "hidden"},
		{"duplicate", []string{alpha, dup}, "both mount"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tgt, err := resolveMock(c.paths)
			if err == nil {
				_ = tgt.close()
				t.Fatalf("resolveMock(%q) = %T, want error naming %q", c.paths, tgt, c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not name %q", err, c.want)
			}
		})
	}
}

func TestMockDisplayJoinsPaths(t *testing.T) {
	base := t.TempDir()
	alpha := filepath.Join(base, "alpha")
	beta := filepath.Join(base, "beta")
	for _, d := range []string{alpha, beta} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tgt, err := resolveMock([]string{alpha, beta})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tgt.close() }()
	want := absPath(alpha) + ", " + absPath(beta)
	if got := tgt.display(); got != want {
		t.Errorf("display = %q, want %q", got, want)
	}
}
