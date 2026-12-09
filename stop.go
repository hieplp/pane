package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"
)

// runStop stops the pane answering on a local addr.
func runStop(addr string, out io.Writer) bool {
	return stopAt(addr, out, stopProcess)
}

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
	if err := signal(st.PID); err != nil {
		printDown(out, fmt.Errorf("pane did not stop (pid %d): %w", st.PID, err))
		return false
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := statusOf(addr); err != nil {
			fmt.Fprintf(out, "%s pane stopped\n", paint(out, "32", "●"))
			statusField(out, "pid", strconv.Itoa(st.PID))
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

// isLocalAddr reports whether addr names an interface of this host, so a
// status PID can be signalled locally. localhost always counts.
func isLocalAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.Equal(ip) {
			return true
		}
	}
	return false
}
