package main

import (
	"net/http"
	"net/http/httptest"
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
