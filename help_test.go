package main

import (
	"strings"
	"testing"
)

func TestPrintHelp(t *testing.T) {
	var out strings.Builder
	printHelp(&out)
	for _, want := range []string{
		"pane [-addr addr] [dir|file]",
		"pane mock [-addr addr] dir...",
		"pane status [-addr addr]",
		"pane stop [-addr addr]",
		"pane help",
		"-addr addr",
		"-h, -help",
		`"0.0.0.0:8090"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help does not name %q:\n%s", want, out.String())
		}
	}
}
