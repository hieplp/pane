package main

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// servedMock is several served roots under one URL: /<name>/ serves each, and /
// lists them. A mock page that fetches JSON or loads JavaScript needs an HTTP
// origin, and one port keeps one status and one stop for the whole set.
type servedMock struct {
	roots []mockRoot
}

type mockRoot struct {
	name string
	root *os.Root
	path string
}

func (t *servedMock) handler() http.Handler { return newMockHandler(t.roots) }

func (t *servedMock) display() string {
	paths := make([]string, len(t.roots))
	for i, r := range t.roots {
		paths[i] = r.path
	}
	return strings.Join(paths, ", ")
}

func (t *servedMock) close() error {
	var err error
	for _, r := range t.roots {
		err = errors.Join(err, r.root.Close())
	}
	return err
}

// resolveMock opens every directory as a served root named by its base name. A
// name that cannot be a URL prefix, or that two directories share, is a startup
// error rather than a mount that hides or shadows another.
func resolveMock(paths []string) (servedTarget, error) {
	if len(paths) == 0 {
		return nil, errors.New("mock needs at least one directory to serve")
	}
	m := &servedMock{}
	byName := make(map[string]string, len(paths))
	abort := func(err error) (servedTarget, error) {
		_ = m.close()
		return nil, err
	}
	for _, p := range paths {
		info, err := os.Stat(p) //nolint:gosec // G703: p is the operator's mock directory.
		if err != nil {
			return abort(err)
		}
		if !info.IsDir() {
			return abort(fmt.Errorf("%s is not a directory; mock serves directories", p))
		}
		abs := absPath(p)
		name := filepath.Base(abs)
		if name == string(filepath.Separator) || name == "." || name == ".." {
			return abort(fmt.Errorf("%s cannot be a mount name", p))
		}
		if hidden(name) {
			return abort(fmt.Errorf("%s is a hidden entry, which pane never serves", p))
		}
		if prev, ok := byName[name]; ok {
			return abort(fmt.Errorf("%s and %s both mount at /%s/; rename one", prev, p, name))
		}
		root, err := os.OpenRoot(p)
		if err != nil {
			return abort(err)
		}
		byName[name] = p
		m.roots = append(m.roots, mockRoot{name: name, root: root, path: abs})
	}
	return m, nil
}

// newMockHandler routes /<name>/ into that root's own file server and answers /
// with a link to each mount. Names come from the filesystem, so they are matched
// literally instead of becoming ServeMux patterns.
func newMockHandler(roots []mockRoot) http.Handler {
	routes := make([]mockRoute, len(roots))
	for i, r := range roots {
		routes[i] = mockRoute{name: r.name, handler: newHandler(r.root)}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			writeMockIndex(w, roots)
			return
		}
		name, rest, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		for _, route := range routes {
			if route.name != name {
				continue
			}
			if !ok {
				// Without the slash, the page's relative URLs would resolve one
				// level up, outside its mount.
				loc := r.URL.EscapedPath() + "/"
				if r.URL.RawQuery != "" {
					loc += "?" + r.URL.RawQuery
				}
				//nolint:gosec // G710: loc is built from the request path, same origin.
				http.Redirect(w, r, loc, http.StatusMovedPermanently)
				return
			}
			// Clone only what changes, as http.StripPrefix does: the inner
			// handler reads the original headers and trailer untouched.
			inner := *r
			innerURL := *r.URL
			innerURL.Path = "/" + rest
			innerURL.RawPath = ""
			inner.URL = &innerURL
			route.handler.ServeHTTP(w, &inner)
			return
		}
		http.NotFound(w, r)
	})
}

type mockRoute struct {
	name    string
	handler http.Handler
}

// writeMockIndex links every mount, so a set of folders needs no hand-written
// menu.
func writeMockIndex(w http.ResponseWriter, roots []mockRoot) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fmt.Fprint(w, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>pane mock</title>\n<h1>pane mock</h1>\n<ul>\n")
	for _, r := range roots {
		href := "/" + url.PathEscape(r.name) + "/"
		fmt.Fprintf(w, "<li><a href=\"%s\">%s</a></li>\n", html.EscapeString(href), html.EscapeString(r.name))
	}
	fmt.Fprint(w, "</ul>\n")
}
