package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestStopAt(t *testing.T) {
	const wantPID = 42
	srv := httptest.NewServer(newStatusHandler(http.NotFoundHandler(), status{
		Serving: "/tmp/thing",
		URL:     "http://pane.test/",
		PID:     wantPID,
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	var out strings.Builder
	ok := stopAt(addr, &out, func(pid int) error {
		if pid != wantPID {
			t.Errorf("signalled pid %d, want %d", pid, wantPID)
		}
		srv.Close()
		return nil
	})
	if !ok {
		t.Fatalf("stopAt = false, output %q", out.String())
	}
	const want = "● pane stopped\n  pid      42\n"
	if got := out.String(); got != want {
		t.Errorf("stop output = %q, want %q", got, want)
	}
}

func TestStopAtNotRunning(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := strings.TrimPrefix(srv.URL, "http://")
	srv.Close()

	var out strings.Builder
	ok := stopAt(addr, &out, func(int) error {
		t.Fatal("signalled a stopped pane")
		return nil
	})
	if ok {
		t.Fatal("stopAt = true, want false")
	}
	want := "○ pane is not running at " + addr + "\n"
	if got := out.String(); got != want {
		t.Errorf("stop output = %q, want %q", got, want)
	}
}

func TestStopAtNonLocal(t *testing.T) {
	var out strings.Builder
	ok := stopAt("203.0.113.1:8090", &out, func(int) error {
		t.Fatal("signalled a remote pane")
		return nil
	})
	if ok {
		t.Fatal("stopAt = true, want false")
	}
	const want = "○ pane stop must run on the host: 203.0.113.1:8090 is not a local address\n"
	if got := out.String(); got != want {
		t.Errorf("stop output = %q, want %q", got, want)
	}
}

// TestStopAtIgnoresProcessDone pins the race where pane exits between the
// status probe and the signal: the end state is already what stop wants.
func TestStopAtIgnoresProcessDone(t *testing.T) {
	const wantPID = 42
	srv := httptest.NewServer(newStatusHandler(http.NotFoundHandler(), status{
		Serving: "/tmp/thing",
		URL:     "http://pane.test/",
		PID:     wantPID,
	}))
	addr := strings.TrimPrefix(srv.URL, "http://")

	var out strings.Builder
	ok := stopAt(addr, &out, func(pid int) error {
		if pid != wantPID {
			t.Errorf("signalled pid %d, want %d", pid, wantPID)
		}
		srv.Close()
		return os.ErrProcessDone
	})
	if !ok {
		t.Fatalf("stopAt = false, output %q", out.String())
	}
	if !strings.Contains(out.String(), "pane stopped") {
		t.Errorf("stop output = %q, want the stopped block", out.String())
	}
}

// TestStopAtSignalError pins the user-visible failure when the signal cannot be
// delivered.
func TestStopAtSignalError(t *testing.T) {
	srv := httptest.NewServer(newStatusHandler(http.NotFoundHandler(), status{
		Serving: "/tmp/thing",
		URL:     "http://pane.test/",
		PID:     42,
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	var out strings.Builder
	ok := stopAt(addr, &out, func(int) error { return errors.New("term denied") })
	if ok {
		t.Fatal("stopAt = true, want false")
	}
	if want := "pane did not stop (pid 42): term denied"; !strings.Contains(out.String(), want) {
		t.Errorf("stop output = %q, want %q", out.String(), want)
	}
}
