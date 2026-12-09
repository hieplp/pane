// Command pane serves one directory tree read-only over HTTP, so HTML written
// inside code-server can be opened in a browser on another device. See
// GLOSSARY.md for the vocabulary and docs/adr/ for the boundary decisions.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"
)

// defaultAddr binds every interface; on a tailnet host that is the tailnet
// address plus loopback (ADR-0002: no Serve mount, no TLS).
const defaultAddr = "0.0.0.0:8090"

type config struct {
	dir  string
	addr string
}

func main() {
	cfg, err := parseArgs(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		log.Fatal(err)
	}
	if err := run(cfg, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// parseArgs validates the served root before anything listens: a typo in -dir
// must fail loudly rather than expose a different tree.
func parseArgs(args []string) (config, error) {
	fs := flag.NewFlagSet("pane", flag.ContinueOnError)
	dir := fs.String("dir", "", "served root: the only directory tree pane exposes (required)")
	addr := fs.String("addr", defaultAddr, "address to listen on")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if *dir == "" {
		return config{}, errors.New("-dir is required: name the directory tree to serve")
	}
	info, err := os.Stat(*dir)
	if err != nil {
		return config{}, fmt.Errorf("-dir %s: %w", *dir, err)
	}
	if !info.IsDir() {
		return config{}, fmt.Errorf("-dir %s is not a directory", *dir)
	}
	return config{dir: *dir, addr: *addr}, nil
}

// newHandler serves the root through boundaryFS, so the standard file server
// never sees a hidden entry, an escape, or an error a client could probe. It
// also names a plain-text type for files a browser would otherwise sniff and
// run as HTML: markdown and unknown extensions.
func newHandler(root *os.Root) http.Handler {
	fsys := boundaryFS{root}
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPlainTextFile(fsys, r.URL.Path) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		files.ServeHTTP(w, r)
	})
}

// isPlainTextFile reports whether target resolves to a regular file whose
// extension has no browser type or is markdown. The stat keeps 404 responses
// for hidden entries, escapes and missing paths identical to a missing path's.
func isPlainTextFile(fsys boundaryFS, target string) bool {
	if strings.HasSuffix(target, "/") {
		return false
	}
	name := strings.TrimPrefix(path.Clean("/"+target), "/")
	ext := strings.ToLower(path.Ext(name))
	if ext != ".md" && mime.TypeByExtension(ext) != "" {
		return false
	}
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	return err == nil && info.Mode().IsRegular()
}

// run serves until SIGINT/SIGTERM, then shuts down within the timeout and
// closes the served root.
func run(cfg config, out io.Writer) error {
	root, err := os.OpenRoot(cfg.dir)
	if err != nil {
		return err
	}
	defer root.Close()

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}

	srv := &http.Server{Handler: newHandler(root)}
	fmt.Fprintf(out, "pane serving %s at http://%s/\n", cfg.dir, hostForURL(ln.Addr().String()))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
		srv.Close()
	}
	return nil
}

// hostForURL replaces a wildcard listen address with the host name, so the
// printed URL is one a browser can actually open.
func hostForURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch host {
	case "", "0.0.0.0", "::":
		if name, err := os.Hostname(); err == nil {
			host = name
		}
	}
	return net.JoinHostPort(host, port)
}
