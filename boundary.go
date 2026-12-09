package main

import (
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// boundaryFS is the served root as an fs.FS. Hidden entries, escapes and
// missing files are all fs.ErrNotExist, so a client cannot tell which case it
// hit; confinement itself stays with the OS handle.
//
// shortcut: os.Root refuses absolute symlink targets, so an absolute link that
// stays inside the served root still 404s; upgrade if os.Root follows them.
type boundaryFS struct {
	root *os.Root
}

func (b boundaryFS) Open(name string) (fs.File, error) {
	if !noHiddenEntry(name) {
		return nil, fs.ErrNotExist
	}
	f, err := b.root.Open(name)
	if err != nil {
		return nil, fs.ErrNotExist
	}
	return boundaryFile{root: b.root, name: name, File: f}, nil
}

// boundaryFile drops hidden entries and entries that do not resolve inside the
// served root from directory reads, so listings name nothing unservable.
type boundaryFile struct {
	root *os.Root
	name string
	*os.File
}

// ReadDir drops hidden entries and entries that do not resolve inside the
// served root, so listings name nothing unservable.
func (f boundaryFile) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := f.File.ReadDir(n)
	kept := entries[:0]
	for _, e := range entries {
		if f.listable(e) {
			kept = append(kept, e)
		}
	}
	// fs.ReadDirFile requires a non-nil error for an empty slice, and n > 0
	// caps the count, so filtered chunks can come back short.
	if n > 0 && len(kept) == 0 && err == nil {
		return kept, io.EOF
	}
	return kept, err
}

// listable reports whether an entry's own page loads: hidden names never list,
// entries that do not resolve inside the served root are dropped, and so are
// unreadable entries, rather than listing a link that only 404s.
func (f boundaryFile) listable(e fs.DirEntry) bool {
	if hidden(e.Name()) {
		return false
	}
	name := path.Join(f.name, e.Name())
	typ := e.Type()
	if typ&fs.ModeSymlink != 0 {
		info, err := f.root.Stat(name)
		if err != nil {
			return false
		}
		typ = info.Mode().Type()
	}
	if !typ.IsRegular() && !typ.IsDir() {
		return false
	}
	file, err := f.root.Open(name)
	if err != nil {
		return false
	}
	file.Close()
	return true
}

// hidden reports whether a single path element is a hidden entry.
func hidden(name string) bool {
	return strings.HasPrefix(name, ".")
}

// noHiddenEntry reports whether name is a valid fs path with no hidden
// (dot-prefixed) element. It says nothing about escapes; os.Root owns those.
func noHiddenEntry(name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	if name == "." {
		return true
	}
	for part := range strings.SplitSeq(name, "/") {
		if hidden(part) {
			return false
		}
	}
	return true
}
