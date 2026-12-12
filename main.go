// Command pane serves one directory tree, one file, or several mockup folders
// read-only over HTTP, so HTML written inside code-server can be opened in a
// browser on another device. See GLOSSARY.md for the vocabulary and docs/adr/
// for the boundary decisions.
package main

import (
	"log"
	"os"
)

func main() {
	cmd, err := parseArgs(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	code, err := cmd.execute(os.Stdout)
	if err != nil {
		log.Fatal(err)
	}
	if code != 0 {
		os.Exit(code)
	}
}
