package main

import (
	"context"
	"errors"
	"flag"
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

type mockCommand struct {
	addr   string
	target servedTarget
}

func (c mockCommand) execute(out io.Writer) (int, error) {
	return serveTarget(c.addr, c.target, out)
}

// serveTarget listens and serves one target until a signal or a listener
// failure, then closes the target.
func serveTarget(addr string, target servedTarget, out io.Writer) (int, error) {
	defer target.close()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return 0, err
	}
	// A second Ctrl-C stops at once: restore the default disposition as soon as
	// the first signal cancels the context.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
	}()
	if err := serve(ctx, ln, target, out); err != nil {
		return 0, err
	}
	return 0, nil
}

// parseArgs validates the target before anything listens: a typo must fail
// loudly rather than expose a different tree or file. With no path it serves
// the current directory.
func parseArgs(args []string) (command, error) {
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
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		targets = append(targets, args[0])
		args = args[1:]
	}
	if *h || *helpFlag {
		return helpCommand{}, nil
	}
	// mock takes every remaining word as a directory; the other subcommands stay
	// single-target.
	if len(targets) > 0 && targets[0] == "mock" {
		dirs := append(targets[1:], literal...)
		if len(dirs) == 0 {
			return nil, errors.New("mock needs at least one directory to serve")
		}
		t, err := resolveMock(dirs)
		if err != nil {
			return nil, err
		}
		return mockCommand{addr: *addr, target: t}, nil
	}
	targets = append(targets, literal...)
	if len(targets) > 1 {
		return nil, errors.New("name at most one directory or file to serve")
	}
	if len(targets) == 1 && len(literal) == 0 {
		switch targets[0] {
		case "help":
			return helpCommand{}, nil
		case "status":
			return statusCommand{addr: *addr}, nil
		case "stop":
			return stopCommand{addr: *addr}, nil
		}
	}
	targetPath := "."
	if len(targets) == 1 {
		targetPath = targets[0]
	}
	t, err := resolveTarget(targetPath)
	if err != nil {
		return nil, err
	}
	return serveCommand{addr: *addr, target: t}, nil
}
