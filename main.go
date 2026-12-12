// Command pane serves one directory tree or one file read-only over HTTP, so
// HTML written inside code-server can be opened in a browser on another
// device. See GLOSSARY.md for the vocabulary and docs/adr/ for the boundary
// decisions.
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
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// defaultAddr binds every interface; on a tailnet host that is the tailnet
// address plus loopback (ADR-0002: no Serve mount, no TLS).
const defaultAddr = "0.0.0.0:8090"

type config struct {
	dir    string // served root; empty when file is set
	file   string // served file; empty when dir is set
	addr   string
	status bool
	stop   bool
	help   bool
}

func main() {
	cfg, err := parseArgs(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if cfg.help {
		printHelp(os.Stdout)
		return
	}
	if cfg.status {
		if !runStatus(cfg.addr, os.Stdout) {
			os.Exit(1)
		}
		return
	}
	if cfg.stop {
		if !runStop(cfg.addr, os.Stdout) {
			os.Exit(1)
		}
		return
	}
	if err := run(cfg, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// parseArgs validates the target before anything listens: a typo must fail
// loudly rather than expose a different tree or file. With no path it serves
// the current directory.
func parseArgs(args []string) (config, error) {
	fs := flag.NewFlagSet("pane", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr, "address to listen on; with status or stop, the address to check")
	h := fs.Bool("h", false, "show this help")
	helpFlag := fs.Bool("help", false, "show this help")
	fs.Usage = func() {
		printHelp(fs.Output())
	}
	// "--" ends flag parsing for good: the words after it are targets even when
	// one matches a subcommand.
	var literal []string
	if i := slices.Index(args, "--"); i >= 0 {
		literal, args = args[i+1:], args[:i]
	}
	// Parse in rounds so -addr may follow the path, as it naturally does.
	var targets []string
	for {
		if err := fs.Parse(args); err != nil {
			return config{}, err
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		targets = append(targets, args[0])
		args = args[1:]
	}
	if *h || *helpFlag {
		return config{help: true}, nil
	}
	targets = append(targets, literal...)
	if len(targets) > 1 {
		return config{}, errors.New("name at most one directory or file to serve")
	}
	if len(targets) == 1 && len(literal) == 0 {
		switch targets[0] {
		case "help":
			return config{help: true}, nil
		case "status":
			return config{status: true, addr: *addr}, nil
		case "stop":
			return config{stop: true, addr: *addr}, nil
		}
	}
	target := "."
	if len(targets) == 1 {
		target = targets[0]
	}
	info, err := os.Stat(target)
	if err != nil {
		return config{}, fmt.Errorf("%s: %w", target, err)
	}
	if info.IsDir() {
		return config{dir: target, addr: *addr}, nil
	}
	if !info.Mode().IsRegular() {
		return config{}, fmt.Errorf("%s is neither a directory nor a regular file", target)
	}
	if hidden(filepath.Base(target)) {
		return config{}, fmt.Errorf("%s is a hidden entry, which pane never serves", target)
	}
	return config{file: target, addr: *addr}, nil
}

// newHandler serves the root through boundaryFS, so the standard file server
// never sees a hidden entry, an escape, or an error a client could probe. It
// also names a plain-text type for files a browser would otherwise sniff and
// run as HTML: markdown and unknown extensions.
func newHandler(root *os.Root) http.Handler {
	fsys := boundaryFS{root}
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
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
	if !plainTextName(name) {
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/"+base {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		f, err := os.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		if plain {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		http.ServeContent(w, r, base, info.ModTime(), f)
	})
}

// run serves until SIGINT/SIGTERM, then shuts down within the timeout and
// closes the served root when there is one.
func run(cfg config, out io.Writer) error {
	var handler http.Handler
	target := cfg.dir
	if cfg.file != "" {
		target = cfg.file
		handler = newFileHandler(cfg.file)
	} else {
		root, err := os.OpenRoot(cfg.dir)
		if err != nil {
			return err
		}
		defer root.Close()
		handler = newHandler(root)
	}

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}

	display := target
	if abs, err := filepath.Abs(target); err == nil {
		display = abs
	}
	st := status{
		Serving: display,
		URL:     "http://" + urlHost(ln.Addr().String(), defaultHost()) + "/",
		PID:     os.Getpid(),
	}
	handler = newStatusHandler(handler, st)
	// No WriteTimeout: it would cut a large download short.
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	printStatus(out, st)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		// Restore the default disposition so a second Ctrl-C stops at once.
		stop()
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

// urlHost replaces a wildcard listen address with a host a browser can open.
func urlHost(addr, wildcard string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = wildcard
	}
	return net.JoinHostPort(host, port)
}

// defaultHost is the tailnet IPv4 address when there is one: it needs no DNS
// and is reachable from every device on the tailnet. It falls back to the host
// name, then to localhost.
func defaultHost() string {
	if ip := tailnetIP(); ip != "" {
		return ip
	}
	if name, err := os.Hostname(); err == nil {
		return name
	}
	return "localhost"
}

// tailnetIP returns this host's Tailscale IPv4 address, or "" when it has
// none. Tailscale allocates from the 100.64.0.0/10 shared address range.
func tailnetIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		if isTailnetIP(ipnet.IP) {
			return ipnet.IP.To4().String()
		}
	}
	return ""
}

func isTailnetIP(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] < 128
}
