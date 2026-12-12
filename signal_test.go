//go:build unix

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	serveChildEnv = "PANE_TEST_SERVE_CHILD"
	serveDirEnv   = "PANE_TEST_SERVE_DIR"
)

// TestServeTargetStopsOnSIGTERM drives the real signal path: a child test
// binary runs serveTarget and must exit cleanly when signalled.
func TestServeTargetStopsOnSIGTERM(t *testing.T) {
	if os.Getenv(serveChildEnv) == "1" {
		serveChild()
		return
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestServeTargetStopsOnSIGTERM$")
	cmd.Env = append(os.Environ(), serveChildEnv+"=1", serveDirEnv+"="+dir)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	ready := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if strings.Contains(sc.Text(), "pane is running") {
				ready <- nil
				return
			}
		}
		if err := sc.Err(); err != nil {
			ready <- err
			return
		}
		ready <- errors.New("child exited before the running block")
	}()
	select {
	case err := <-ready:
		if err != nil {
			t.Fatalf("server never started: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server never started")
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal child: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("child after SIGTERM: %v", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("child did not stop within 6s of SIGTERM")
	}
}

func serveChild() {
	cmd, err := parseArgs([]string{"-addr", "127.0.0.1:0", os.Getenv(serveDirEnv)})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code, err := cmd.execute(os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}
