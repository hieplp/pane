// Command pane serves one directory tree, one file, or several mockup folders
// read-only over HTTP, so HTML written inside code-server can be opened in a
// browser on another device. See GLOSSARY.md for the vocabulary and docs/adr/
// for the boundary decisions.
package main

import (
	"errors"
	"fmt"
	"os"
)

func main() {
	cmd, err := parseArgs(os.Args[1:])
	if err != nil {
		fail(err)
	}
	code, err := cmd.execute(os.Stdout)
	if err != nil {
		fail(err)
	}
	os.Exit(code)
}

// fail exits with one plain stderr line; pane's output carries no timestamps.
// A flag error already printed its message and the usage block.
func fail(err error) {
	if _, ok := errors.AsType[usageError](err); !ok {
		fmt.Fprintln(os.Stderr, "pane:", err)
	}
	os.Exit(1)
}
