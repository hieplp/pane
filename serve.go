package main

import (
	"context"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// servePolicy decides whether a response must be plain text. It is the one
// place pane sets the headers that keep a browser from sniffing a file into a
// page.
type servePolicy func(*http.Request) bool

func (p servePolicy) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if p(r) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		next.ServeHTTP(w, r)
	})
}

// newHandler serves the root through boundaryFS, so the standard file server
// never sees a hidden entry, an escape, or an error a client could probe. It
// also names a plain-text type for files a browser would otherwise sniff and
// run as HTML: markdown and unknown extensions.
func newHandler(root *os.Root) http.Handler {
	fsys := boundaryFS{root}
	files := http.FileServerFS(fsys)
	return servePolicy(func(r *http.Request) bool {
		return isPlainTextFile(fsys, r.URL.Path)
	}).wrap(files)
}

// isPlainTextFile reports whether target resolves to a regular file whose
// extension has no browser type or is markdown. The stat keeps 404 responses
// for hidden entries, escapes and missing paths identical to a missing path's.
func isPlainTextFile(fsys boundaryFS, target string) bool {
	if strings.HasSuffix(target, "/") {
		return false
	}
	name := strings.TrimPrefix(path.Clean("/"+target), "/")
	if !plainTextName(name) {
		return false
	}
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	return err == nil && info.Mode().IsRegular()
}

// plainTextName reports whether a name must be served as text/plain: markdown,
// or an extension a browser has no type for. Without the forced header a
// browser would sniff the bytes and could run them as a page.
func plainTextName(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".md" || mime.TypeByExtension(ext) == ""
}

// newFileHandler serves exactly one file at / and under its own name,
// reopening it per request so a regenerated file needs no restart. Relative
// assets are not served: a page that needs them uses directory mode.
func newFileHandler(name string) http.Handler {
	base := filepath.Base(name)
	plain := plainTextName(base)
	return servePolicy(func(*http.Request) bool {
		return plain
	}).wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/"+base {
			http.NotFound(w, r)
			return
		}
		// Stat before open: open(2) on a FIFO placed at this path would block
		// the handler forever.
		if info, err := os.Stat(name); err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		f, err := os.Open(name) //nolint:gosec // G304: name is the served file the operator chose.
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, base, info.ModTime(), f)
	}))
}

// serve answers on ln until ctx is cancelled or the listener fails, then shuts
// down within the timeout. The caller owns the listener and the signals.
func serve(ctx context.Context, ln net.Listener, tgt servedTarget, out io.Writer) error {
	display := tgt.display()
	st := status{
		Serving: display,
		URL:     "http://" + urlHost(ln.Addr().String()) + "/",
		PID:     os.Getpid(),
	}
	handler := newStatusHandler(tgt.handler(), st)
	// No WriteTimeout: it would cut a large download short.
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	printStatus(out, st)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// A response still streaming past the timeout is not a failure: stop
		// the server outright and report a clean exit.
		_ = srv.Close()
	}
	return nil
}
