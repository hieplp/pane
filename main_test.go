package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	cases := []struct {
		name string
		args []string
		// wantErr is a substring the error must name.
		wantErr  string
		wantDir  string
		wantAddr string
		wantHelp bool
	}{
		{name: "missing -dir", args: nil, wantErr: "-dir"},
		{name: "empty -dir", args: []string{"-dir", ""}, wantErr: "-dir"},
		{name: "missing path", args: []string{"-dir", "/nope/nope"}, wantErr: "/nope/nope"},
		{name: "regular file", args: []string{"-dir", file}, wantErr: file},
		// The default is the host's tailnet address, pinned from the spec.
		{name: "dir only", args: []string{"-dir", dir}, wantDir: dir, wantAddr: "100.79.39.117:8090"},
		{name: "dir and addr", args: []string{"-dir", dir, "-addr", "127.0.0.1:0"}, wantDir: dir, wantAddr: "127.0.0.1:0"},
		{name: "help", args: []string{"-h"}, wantHelp: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseArgs(c.args)
			if c.wantHelp {
				if !errors.Is(err, flag.ErrHelp) {
					t.Fatalf("parseArgs(%q) error = %v, want flag.ErrHelp", c.args, err)
				}
				return
			}
			if c.wantErr != "" {
				if err == nil {
					t.Fatalf("parseArgs(%q) = %+v, want error naming %q", c.args, got, c.wantErr)
				}
				if !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("error %q does not name %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs(%q): %v", c.args, err)
			}
			if got.dir != c.wantDir {
				t.Errorf("dir = %q, want %q", got.dir, c.wantDir)
			}
			if got.addr != c.wantAddr {
				t.Errorf("addr = %q, want %q", got.addr, c.wantAddr)
			}
		})
	}
}

func TestHostForURL(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	wildcard := host + ":8090"
	cases := []struct{ in, want string }{
		{"100.79.39.117:8090", "100.79.39.117:8090"},
		{"127.0.0.1:0", "127.0.0.1:0"},
		{":8090", wildcard},
		{"0.0.0.0:8090", wildcard},
		{"[::]:8090", wildcard},
	}
	for _, c := range cases {
		if got := hostForURL(c.in); got != c.want {
			t.Errorf("hostForURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
