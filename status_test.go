package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStatusHandler(t *testing.T) {
	want := status{Serving: "/tmp/thing", URL: "http://pane.test/", PID: 42}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h := newStatusHandler(next, want)

	got := getResponse(t, h, statusPath)
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", got.status)
	}
	if ct := got.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if cc := got.header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	var st status
	if err := json.Unmarshal(got.body, &st); err != nil {
		t.Fatalf("status body %q: %v", got.body, err)
	}
	if st != want {
		t.Errorf("status = %+v, want %+v", st, want)
	}

	if got := getResponse(t, h, "/elsewhere"); got.status != http.StatusTeapot {
		t.Errorf("/elsewhere status = %d, want the wrapped handler's 418", got.status)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, statusPath, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want 405", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
		t.Errorf("Allow = %q, want GET, HEAD", allow)
	}
}

func TestStatusOf(t *testing.T) {
	want := status{Serving: "/tmp/thing", URL: "http://pane.test/", PID: 42}
	srv := httptest.NewServer(newStatusHandler(http.NotFoundHandler(), want))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	got, err := statusOf(addr)
	if err != nil {
		t.Fatalf("statusOf(%q): %v", addr, err)
	}
	if got != want {
		t.Errorf("statusOf = %+v, want %+v", got, want)
	}
}

// TestStatusOfRejectsNonPositivePID pins the guard that keeps pane stop from
// signalling 0 or a negative PID, which reaches a whole process group.
func TestStatusOfRejectsNonPositivePID(t *testing.T) {
	for _, pid := range []int{0, -2} {
		srv := httptest.NewServer(newStatusHandler(http.NotFoundHandler(), status{
			Serving: "/tmp/thing",
			URL:     "http://pane.test/",
			PID:     pid,
		}))
		_, err := statusOf(strings.TrimPrefix(srv.URL, "http://"))
		srv.Close()
		if err == nil {
			t.Errorf("statusOf(pid %d) = nil error, want the not-pane error", pid)
		}
	}
}

func TestStatusOfNotPane(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := strings.TrimPrefix(srv.URL, "http://")
	if _, err := statusOf(addr); err == nil {
		t.Error("statusOf(plain server) = nil error, want not-pane error")
	}
	srv.Close()
	if _, err := statusOf(addr); err == nil {
		t.Error("statusOf(stopped server) = nil error, want not-running error")
	}
}

func TestRunStatusOutput(t *testing.T) {
	want := status{Serving: "/tmp/thing", URL: "http://pane.test/", PID: 42}
	srv := httptest.NewServer(newStatusHandler(http.NotFoundHandler(), want))
	defer srv.Close()

	var out strings.Builder
	if !runStatus(strings.TrimPrefix(srv.URL, "http://"), &out) {
		t.Fatal("runStatus = false, want true")
	}
	const wantBlock = "● pane is running\n" +
		"  serving  /tmp/thing\n" +
		"  url      http://pane.test/\n" +
		"  pid      42\n"
	if got := out.String(); got != wantBlock {
		t.Errorf("status block = %q, want %q", got, wantBlock)
	}
}

func TestRunStatusNotRunning(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := strings.TrimPrefix(srv.URL, "http://")
	srv.Close()

	var out strings.Builder
	if runStatus(addr, &out) {
		t.Fatal("runStatus = true, want false")
	}
	want := "○ pane is not running at " + addr + "\n"
	if got := out.String(); got != want {
		t.Errorf("status line = %q, want %q", got, want)
	}
}

func TestDialAddr(t *testing.T) {
	cases := []struct{ in, want string }{
		{"0.0.0.0:8090", "127.0.0.1:8090"},
		{":8090", "127.0.0.1:8090"},
		{"[::]:8090", "127.0.0.1:8090"},
		{"127.0.0.1:8090", "127.0.0.1:8090"},
		{"100.64.0.1:8090", "100.64.0.1:8090"},
	}
	for _, c := range cases {
		if got := dialAddr(c.in); got != c.want {
			t.Errorf("dialAddr(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
