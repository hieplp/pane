package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	siteIndex = `<!doctype html>
<html><head><link rel="stylesheet" href="style.css"></head>
<body><img src="logo.png" alt="logo"><p>root page</p></body></html>
`
	siteCSS      = "body { color: rgb(1, 2, 3); }\n"
	siteMarkdown = "<h1>markdown is not a page</h1>\n"
	siteWeird    = "<!doctype html><script>alert('unknown type')</script>\n"
	siteText     = "plain text\n"
	siteHTML     = "<!doctype html><p>a real page</p>\n"
	siteSubIndex = "<!doctype html><p>sub page</p>\n"
	siteRange    = "0123456789"
)

// site is a fixture tree shaped like a real page: a root index.html with an
// external stylesheet and an image, a nested page, a directory with no index,
// one hidden entry, and files whose types must not become HTML.
type site struct {
	h   http.Handler
	png []byte
}

func newSite(t *testing.T) site {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	pngBytes := buf.Bytes()

	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("index.html", siteIndex)
	write("style.css", siteCSS)
	write("logo.png", string(pngBytes))
	write("notes.md", siteMarkdown)
	write("blob.weird", siteWeird)
	write("plain.txt", siteText)
	write("page.html", siteHTML)
	write("range.txt", siteRange)
	write("sub/index.html", siteSubIndex)
	write("sub/sibling.txt", "sibling\n")
	write("listing/child.txt", "child\n")
	write(".hidden.html", "<!doctype html><p>hidden entry</p>\n")

	return site{h: newHandler(openRoot(t, dir)), png: pngBytes}
}

func TestPlainTextTypesCannotExecute(t *testing.T) {
	s := newSite(t)
	cases := []struct{ target, body string }{
		{"/notes.md", siteMarkdown},
		{"/blob.weird", siteWeird},
		{"/plain.txt", siteText},
	}
	for _, c := range cases {
		got := getResponse(t, s.h, c.target)
		if got.status != http.StatusOK {
			t.Errorf("%s status = %d, want 200", c.target, got.status)
			continue
		}
		if ctype := got.header.Get("Content-Type"); ctype != "text/plain; charset=utf-8" {
			t.Errorf("%s Content-Type = %q, want text/plain: browsers must not run it", c.target, ctype)
		}
		if string(got.body) != c.body {
			t.Errorf("%s body = %q, want %q", c.target, got.body, c.body)
		}
	}
}

func TestHTMLStillRendersAsHTML(t *testing.T) {
	s := newSite(t)
	// A dot segment is cleaned away before serving, so it must not change the
	// file's real type.
	for _, target := range []string{"/page.html", "/page.html/."} {
		got := getResponse(t, s.h, target)
		if got.status != http.StatusOK {
			t.Errorf("%s status = %d, want 200", target, got.status)
			continue
		}
		if ctype := got.header.Get("Content-Type"); ctype != "text/html; charset=utf-8" {
			t.Errorf("%s Content-Type = %q, want text/html", target, ctype)
		}
	}
}

// TestPageAssetsServeWithBrowserTypes proves the relative URLs in the fixture
// index.html resolve to files a browser can apply and draw.
func TestPageAssetsServeWithBrowserTypes(t *testing.T) {
	s := newSite(t)
	page := getResponse(t, s.h, "/")
	if page.status != http.StatusOK || string(page.body) != siteIndex {
		t.Fatalf("/ = %d %q, want the root index.html", page.status, page.body)
	}
	if ctype := page.header.Get("Content-Type"); ctype != "text/html; charset=utf-8" {
		t.Errorf("/ Content-Type = %q, want text/html", ctype)
	}
	if opts := page.header.Get("X-Content-Type-Options"); opts != "nosniff" {
		t.Errorf("/ X-Content-Type-Options = %q, want nosniff", opts)
	}

	css := getResponse(t, s.h, "/style.css")
	if css.status != http.StatusOK || string(css.body) != siteCSS {
		t.Errorf("/style.css = %d %q, want the stylesheet", css.status, css.body)
	}
	if ctype := css.header.Get("Content-Type"); ctype != "text/css; charset=utf-8" {
		t.Errorf("/style.css Content-Type = %q, want text/css", ctype)
	}

	img := getResponse(t, s.h, "/logo.png")
	if img.status != http.StatusOK || !bytes.Equal(img.body, s.png) {
		t.Errorf("/logo.png = %d, %d bytes, want the exact image", img.status, len(img.body))
	}
	if ctype := img.header.Get("Content-Type"); ctype != "image/png" {
		t.Errorf("/logo.png Content-Type = %q, want image/png", ctype)
	}
}

func TestRangeReturnsExactlyRequestedBytes(t *testing.T) {
	s := newSite(t)
	cases := []struct{ rangeHeader, want, contentRange string }{
		{"bytes=2-5", "2345", "bytes 2-5/10"},
		{"bytes=-3", "789", "bytes 7-9/10"},
	}
	for _, c := range cases {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/range.txt", nil)
		req.Header.Set("Range", c.rangeHeader)
		rec := httptest.NewRecorder()
		s.h.ServeHTTP(rec, req)
		res := rec.Result()
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusPartialContent {
			t.Errorf("%s status = %d, want 206", c.rangeHeader, res.StatusCode)
			continue
		}
		if string(body) != c.want {
			t.Errorf("%s body = %q, want %q", c.rangeHeader, body, c.want)
		}
		if got := res.Header.Get("Content-Range"); got != c.contentRange {
			t.Errorf("%s Content-Range = %q, want %q", c.rangeHeader, got, c.contentRange)
		}
	}
}

// TestDirectoryConditionalRequests pins the documented cheap reload for a
// served directory: an unchanged file answers 304, a newer one answers 200.
func TestDirectoryConditionalRequests(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "page.html")
	if err := os.WriteFile(name, []byte("<p>page</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	mod := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	if err := os.Chtimes(name, mod, mod); err != nil {
		t.Fatal(err)
	}
	h := newHandler(openRoot(t, dir))

	fresh := getWith(t, h, "/page.html", map[string]string{"If-Modified-Since": mod.Format(http.TimeFormat)})
	if fresh.status != http.StatusNotModified {
		t.Errorf("If-Modified-Since at modtime = %d, want 304", fresh.status)
	}
	stale := getWith(t, h, "/page.html", map[string]string{"If-Modified-Since": mod.Add(-time.Minute).Format(http.TimeFormat)})
	if stale.status != http.StatusOK {
		t.Errorf("stale If-Modified-Since = %d, want 200", stale.status)
	}
}

func TestIndexHTMLRedirectsToDirectory(t *testing.T) {
	s := newSite(t)
	cases := []struct{ target, wantPath, wantBody string }{
		{"/sub/index.html", "/sub/", siteSubIndex},
		{"/index.html", "/", siteIndex},
	}
	for _, c := range cases {
		got := getResponse(t, s.h, c.target)
		if got.status != http.StatusMovedPermanently {
			t.Errorf("%s status = %d, want 301", c.target, got.status)
			continue
		}
		base, err := url.Parse("http://pane.test" + c.target)
		if err != nil {
			t.Fatal(err)
		}
		loc, err := base.Parse(got.header.Get("Location"))
		if err != nil {
			t.Fatalf("%s Location %q: %v", c.target, got.header.Get("Location"), err)
		}
		if loc.Path != c.wantPath {
			t.Errorf("%s redirects to %q, want %q", c.target, loc.Path, c.wantPath)
			continue
		}
		if followed := getResponse(t, s.h, loc.Path); followed.status != http.StatusOK || string(followed.body) != c.wantBody {
			t.Errorf("%s -> %s = %d %q, want the directory index", c.target, loc.Path, followed.status, followed.body)
		}
	}
}

func TestIndexHTMLPrecedesListing(t *testing.T) {
	s := newSite(t)
	cases := []struct{ target, want string }{
		{"/", siteIndex},
		{"/sub/", siteSubIndex},
	}
	for _, c := range cases {
		got := getResponse(t, s.h, c.target)
		if got.status != http.StatusOK || string(got.body) != c.want {
			t.Errorf("%s = %d %q, want its index.html", c.target, got.status, got.body)
		}
	}
	if got := getResponse(t, s.h, "/listing/"); got.status != http.StatusOK || !bytes.Contains(got.body, []byte("child.txt")) {
		t.Errorf("/listing/ = %d %q, want a listing naming child.txt", got.status, got.body)
	}
}

func TestHiddenEntryDoesNotRender(t *testing.T) {
	s := newSite(t)
	got := getResponse(t, s.h, "/.hidden.html")
	if got.status != http.StatusNotFound {
		t.Errorf("/.hidden.html status = %d, want 404", got.status)
	}
	if bytes.Contains(got.body, []byte("hidden entry")) {
		t.Errorf("/.hidden.html body leaks hidden content: %q", got.body)
	}
}

// TestMalformedAndOversizedPathsDoNotCrash drives the handler with paths the
// HTTP parser would reject or the OS cannot resolve, then proves a normal
// request still works.
func TestMalformedAndOversizedPathsDoNotCrash(t *testing.T) {
	s := newSite(t)
	long := strings.Repeat("a", 1<<20)
	targets := []string{
		"/%zz",
		"/" + long,
		"/" + long + "/index.html",
		"/\x00",
		"/" + string([]byte{0xff, 0xfe}),
		"/../../" + long,
	}
	for _, target := range targets {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.URL.Path = target
		rec := httptest.NewRecorder()
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%.20q... panicked: %v", target, r)
				}
			}()
			s.h.ServeHTTP(rec, req)
		}()
		want := http.StatusNotFound
		if strings.HasSuffix(target, "/index.html") {
			// The file server redirects this suffix before resolving it.
			want = http.StatusMovedPermanently
		}
		if rec.Code != want {
			t.Errorf("%.20q... status = %d, want %d", target, rec.Code, want)
		}
	}
	if got := getResponse(t, s.h, "/"); got.status != http.StatusOK || string(got.body) != siteIndex {
		t.Errorf("after bad paths / = %d %q, want the root page", got.status, got.body)
	}
}
