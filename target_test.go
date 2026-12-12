package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestResolveTargetRejectsUnreadableFile pins startup validation: a served
// file pane cannot open must fail loudly, not 404 on every request.
func TestResolveTargetRejectsUnreadableFile(t *testing.T) {
	page := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(page, []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(page, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Open(page); err == nil {
		t.Skip("mode 000 file is still readable; running as root")
	}
	if _, err := resolveTarget(page); err == nil {
		t.Fatal("resolveTarget(unreadable file) = nil error, want an open error")
	}
}
