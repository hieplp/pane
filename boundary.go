package main

import (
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
	f, err := openServable(b.root, name, nil)
	if err != nil {
		return nil, err
	}
	return boundaryFile{root: b.root, name: name, File: f}, nil
}

// boundaryFile is an entry opened under the served root. Its directory reads
// drop what the served tree must not expose.
type boundaryFile struct {
	root *os.Root
	name string
	*os.File
}

// ReadDir drops hidden entries and entries that do not resolve inside the
// served root, so listings name nothing unservable.
func (f boundaryFile) ReadDir(n int) ([]fs.DirEntry, error) {
	// A chunk can filter to empty mid-directory, so keep reading: io.EOF has to
	// mean the real end.
	for {
		entries, err := f.File.ReadDir(n)
		kept := entries[:0]
		for _, e := range entries {
			if f.listable(e) {
				kept = append(kept, e)
			}
		}
		if len(kept) > 0 || err != nil || n <= 0 {
			return kept, err
		}
	}
}

// listable reports whether an entry's own page loads: hidden names never list,
// entries that do not resolve inside the served root are dropped, and so are
// unreadable entries, rather than listing a link that only 404s.
func (f boundaryFile) listable(e fs.DirEntry) bool {
	// A dirent name is raw bytes, so this also drops names that are not a valid
	// fs path and would 404 if listed.
	name := path.Join(f.name, e.Name())
	typ := e.Type()
	file, err := openServable(f.root, name, &typ)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

// openServable applies the one rule for what may be opened under the served
// root: a valid fs path with no hidden element, resolving to a regular file or
// a directory. Every failure is fs.ErrNotExist.
//
// typ is the dirent type when the caller already knows it; nil for a request
// path, which must be stat'ed first so a FIFO is rejected before open waits for
// a writer.
func openServable(root *os.Root, name string, typ *fs.FileMode) (*os.File, error) {
	if !noHiddenEntry(name) {
		return nil, fs.ErrNotExist
	}
	mode := fs.FileMode(0)
	if typ != nil {
		mode = *typ
	}
	if typ == nil || mode&fs.ModeSymlink != 0 {
		info, err := root.Stat(name)
		if err != nil || (!info.Mode().IsRegular() && !info.IsDir()) {
			return nil, fs.ErrNotExist
		}
		mode = info.Mode()
	}
	if !mode.IsRegular() && !mode.IsDir() {
		return nil, fs.ErrNotExist
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, fs.ErrNotExist
	}
	return f, nil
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
