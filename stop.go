package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"time"
)

// stopAt sends SIGTERM to the PID the status report names, then waits for the
// server to stop answering. signal is injectable for tests.
func stopAt(addr string, out io.Writer, signal func(int) error) bool {
	dial := dialAddr(addr)
	if !isLocalAddr(dial) {
		printDown(out, fmt.Errorf("pane stop must run on the host: %s is not a local address", dial))
		return false
	}
	st, err := statusOf(addr)
	if err != nil {
		printDown(out, err)
		return false
	}
	// A process that exited between the probe and the signal is already stopped.
	if err := signal(st.PID); err != nil && !errors.Is(err, os.ErrProcessDone) {
		printDown(out, fmt.Errorf("pane did not stop (pid %d): %w", st.PID, err))
		return false
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := statusOf(addr); err != nil {
			printBlock(out, "pane stopped", reportField{"pid", strconv.Itoa(st.PID)})
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	printDown(out, fmt.Errorf("pane is still running (pid %d)", st.PID))
	return false
}

// stopProcess sends SIGTERM; pane's signal handler shuts it down gracefully.
func stopProcess(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGTERM)
}
