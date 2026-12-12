package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

// servedTarget is the one thing pane serves. The directory and file shapes differ
// enough to be two adapters, but callers only need a handler and a display
// path.
type servedTarget interface {
	handler() http.Handler
	display() string
	close() error
}

type servedRoot struct {
	root *os.Root
	path string
}

func (t *servedRoot) handler() http.Handler { return newHandler(t.root) }

func (t *servedRoot) display() string { return absPath(t.path) }

func (t *servedRoot) close() error { return t.root.Close() }

type servedFile struct {
	path string
}

func (t *servedFile) handler() http.Handler { return newFileHandler(t.path) }

func (t *servedFile) display() string { return absPath(t.path) }

func (t *servedFile) close() error { return nil }

// resolveTarget validates and opens one path as a served root or served file.
// Opening here, not at request time, makes a permission or hidden-entry failure
// a startup error.
func resolveTarget(targetPath string) (servedTarget, error) {
	info, err := os.Stat(targetPath) //nolint:gosec // G703: targetPath is the operator's argument.
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		root, err := os.OpenRoot(targetPath)
		if err != nil {
			return nil, err
		}
		return &servedRoot{root: root, path: targetPath}, nil
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is neither a directory nor a regular file", targetPath)
	}
	if hidden(filepath.Base(targetPath)) {
		return nil, fmt.Errorf("%s is a hidden entry, which pane never serves", targetPath)
	}
	// Open once so an unreadable file fails at startup, not on every request.
	f, err := os.Open(targetPath) //nolint:gosec // G304: targetPath is the operator's argument.
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	return &servedFile{path: targetPath}, nil
}

func absPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
