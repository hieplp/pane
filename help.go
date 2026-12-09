package main

import (
	"fmt"
	"io"
)

// printHelp lists the supported commands and flags.
func printHelp(w io.Writer) {
	const width = 28
	fmt.Fprintln(w, "pane serves one directory tree or one file read-only over HTTP on your tailnet.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintf(w, "  %-*s %s\n", width, "pane [-addr addr] [dir|file]", "serve a folder, a file, or the current directory")
	fmt.Fprintf(w, "  %-*s %s\n", width, "pane status [-addr addr]", "show a running pane's path, URL, and PID")
	fmt.Fprintf(w, "  %-*s %s\n", width, "pane stop [-addr addr]", "stop the running pane")
	fmt.Fprintf(w, "  %-*s %s\n", width, "pane help", "show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  %-*s %s\n", width, "-addr addr", "address to listen on, or to check or stop")
	fmt.Fprintf(w, "  %-*s (default %q)\n", width, "", defaultAddr)
	fmt.Fprintf(w, "  %-*s %s\n", width, "-h", "show this help")
}
