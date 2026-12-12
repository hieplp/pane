package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"syscall"
	"time"
)

// statusPath is pane's own status response. It lives in the hidden namespace,
// which is never a real entry, so it cannot shadow a served file.
const statusPath = "/.pane-status"

// status is what a running pane reports about itself.
type status struct {
	Serving string `json:"serving"`
	URL     string `json:"url"`
	PID     int    `json:"pid"`
}

// valid reports whether a report is complete enough to act on. It also keeps
// pane stop from signalling pid 0 or a negative pid, which reaches a process
// group.
func (s status) valid() bool {
	return s.Serving != "" && s.URL != "" && s.PID > 0
}

// newStatusHandler answers statusPath before delegating every other request,
// so the status response exists in directory and file mode alike.
func newStatusHandler(next http.Handler, st status) http.Handler {
	payload, _ := json.Marshal(st)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != statusPath {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(payload)
	})
}

// runStatus prints the status of the pane answering on addr and reports
// whether one answered.
func runStatus(addr string, out io.Writer) bool {
	st, err := statusOf(addr)
	if err != nil {
		printDown(out, err)
		return false
	}
	printStatus(out, st)
	return true
}

// printDown writes the one-line failure with a red dot on a terminal.
func printDown(out io.Writer, err error) {
	fmt.Fprintf(out, "%s %s\n", paint(out, "31", "○"), err)
}

// printStatus writes the running block.
func printStatus(out io.Writer, st status) {
	printBlock(out, "pane is running",
		reportField{"serving", st.Serving},
		reportField{"url", st.URL},
		reportField{"pid", strconv.Itoa(st.PID)},
	)
}

type reportField struct {
	label, value string
}

// printBlock is the one renderer for a dot-led block, shared by startup,
// status, and stop. The dot is green and the labels dim only when out is a
// terminal, so piped output stays plain.
func printBlock(out io.Writer, title string, fields ...reportField) {
	fmt.Fprintf(out, "%s %s\n", paint(out, "32", "●"), title)
	for _, f := range fields {
		printField(out, f)
	}
}

func printField(out io.Writer, f reportField) {
	fmt.Fprintf(out, "  %s %s\n", paint(out, "2", fmt.Sprintf("%-8s", f.label)), f.value)
}

// paint wraps s in an ANSI color when out is a terminal and NO_COLOR is unset.
func paint(out io.Writer, code, s string) string {
	if os.Getenv("NO_COLOR") != "" {
		return s
	}
	f, ok := out.(*os.File)
	if !ok {
		return s
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// statusOf probes addr for a running pane. Only a valid status response counts;
// another server on the port is reported as such.
func statusOf(addr string) (status, error) {
	dial := dialAddr(addr)
	client := &http.Client{
		Timeout: 2 * time.Second,
		// A status report from another host must not become pane's by redirect.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+dial+statusPath, nil)
	if err != nil {
		return status{}, fmt.Errorf("pane is not running at %s: %w", dial, err)
	}
	resp, err := client.Do(req)
	if errors.Is(err, syscall.ECONNREFUSED) {
		// The common case: nothing is listening, and the address says enough.
		return status{}, fmt.Errorf("pane is not running at %s", dial)
	}
	if err != nil {
		return status{}, fmt.Errorf("pane is not running at %s: %w", dial, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return status{}, fmt.Errorf("something else is listening at %s, not pane", dial)
	}
	var st status
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&st); err != nil || !st.valid() {
		return status{}, fmt.Errorf("something else is listening at %s, not pane", dial)
	}
	return st, nil
}
