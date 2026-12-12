package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"slices"
	"syscall"
)

// command is one pane invocation. The mode is the concrete type, so a command
// cannot carry a target it does not serve.
type command interface {
	execute(out io.Writer) (int, error)
}

type helpCommand struct{}

func (helpCommand) execute(out io.Writer) (int, error) {
	printHelp(out)
	return 0, nil
}

type statusCommand struct{ addr string }

func (c statusCommand) execute(out io.Writer) (int, error) {
	if !runStatus(c.addr, out) {
		return 1, nil
	}
	return 0, nil
}

type stopCommand struct{ addr string }

func (c stopCommand) execute(out io.Writer) (int, error) {
	if !stopAt(c.addr, out, stopProcess) {
		return 1, nil
	}
	return 0, nil
}

type serveCommand struct {
	addr   string
	target servedTarget
}

func (c serveCommand) execute(out io.Writer) (int, error) {
	return serveTarget(c.addr, c.target, out)
}

// serveTarget listens and serves one target until a signal or a listener
// failure, then closes the target.
func serveTarget(addr string, target servedTarget, out io.Writer) (int, error) {
	defer func() { _ = target.close() }()
	// A second Ctrl-C stops at once: restore the default disposition as soon as
	// the first signal cancels the context.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
	}()
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	if err := serve(ctx, ln, target, out); err != nil {
		return 0, err
	}
	return 0, nil
}

// parseArgs validates the target before anything listens: a typo must fail
// loudly rather than expose a different tree or file. With no path it serves
// the current directory.
func parseArgs(args []string) (command, error) {
	opts, words, literal, err := parseFlags(args)
	if err != nil {
		return nil, err
	}
	return commandFor(opts, words, literal)
}

// options is what the flag set decided, before the words become a target.
type options struct {
	addr string
	help bool
}

// usageError is a flag error the flag set already printed with the usage block,
// so main must not print it a second time.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }

// parseFlags parses in rounds so -addr may follow the path, as it naturally
// does. "--" ends flag parsing for good: the words after it are returned apart
// so one matching a subcommand stays a path.
func parseFlags(args []string) (options, []string, []string, error) {
	fs := flag.NewFlagSet("pane", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr, "address to listen on; with status or stop, the address to check")
	h := fs.Bool("h", false, "show this help")
	helpFlag := fs.Bool("help", false, "show this help")
	fs.Usage = func() {
		printHelp(fs.Output())
	}
	var literal []string
	if i := slices.Index(args, "--"); i >= 0 {
		literal, args = args[i+1:], args[:i]
	}
	var words []string
	for {
		if err := fs.Parse(args); err != nil {
			return options{}, nil, nil, usageError{err}
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		words = append(words, args[0])
		args = args[1:]
	}
	if *h || *helpFlag {
		return options{help: true}, words, literal, nil
	}
	if _, _, err := net.SplitHostPort(*addr); err != nil {
		return options{}, nil, nil, fmt.Errorf("-addr %q: %w", *addr, err)
	}
	return options{addr: *addr}, words, literal, nil
}

// commandFor turns the parsed words into the command to run. mock takes every
// remaining word as a directory; the other subcommands stay single-target.
func commandFor(opts options, words, literal []string) (command, error) {
	if opts.help {
		return helpCommand{}, nil
	}
	if len(words) > 0 && words[0] == "mock" {
		dirs := slices.Concat(words[1:], literal)
		if len(dirs) == 0 {
			return nil, errors.New("mock needs at least one directory to serve")
		}
		t, err := resolveMock(dirs)
		if err != nil {
			return nil, err
		}
		return serveCommand{addr: opts.addr, target: t}, nil
	}
	words = slices.Concat(words, literal)
	if len(words) > 1 {
		return nil, errors.New("name at most one directory or file to serve")
	}
	if len(words) == 1 && len(literal) == 0 {
		switch words[0] {
		case "help":
			return helpCommand{}, nil
		case "status":
			return statusCommand{addr: opts.addr}, nil
		case "stop":
			return stopCommand{addr: opts.addr}, nil
		}
	}
	targetPath := "."
	if len(words) == 1 {
		targetPath = words[0]
	}
	t, err := resolveTarget(targetPath)
	if err != nil {
		return nil, err
	}
	return serveCommand{addr: opts.addr, target: t}, nil
}
