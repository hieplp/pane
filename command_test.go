package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type parseCase struct {
	name       string
	args       []string
	wantErr    string
	wantKind   string
	wantPath   string
	wantAddr   string
	wantMounts []string
}

func TestParseArgs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "report.html")
	if err := os.WriteFile(file, []byte("<h1>x</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	hiddenFile := filepath.Join(dir, ".secret")
	if err := os.WriteFile(hiddenFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	hiddenDir := filepath.Join(dir, ".hidden-dir")
	if err := os.Mkdir(hiddenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mockBase := t.TempDir()
	alpha := filepath.Join(mockBase, "alpha")
	beta := filepath.Join(mockBase, "beta")
	for _, d := range []string{alpha, beta} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dupA := filepath.Join(t.TempDir(), "page")
	dupB := filepath.Join(t.TempDir(), "page")
	for _, d := range []string{dupA, dupB} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cases := []parseCase{
		{name: "no target serves cwd", args: nil, wantKind: "serve-root", wantPath: ".", wantAddr: defaultAddr},
		{name: "addr only serves cwd", args: []string{"-addr", "127.0.0.1:0"}, wantKind: "serve-root", wantPath: ".", wantAddr: "127.0.0.1:0"},
		{name: "help command", args: []string{"help"}, wantKind: "help"},
		{name: "help plus target", args: []string{"help", dir}, wantErr: "at most one"},
		{name: "status", args: []string{"status"}, wantKind: "status", wantAddr: defaultAddr},
		{name: "stop", args: []string{"stop"}, wantKind: "stop", wantAddr: defaultAddr},
		{name: "stop and addr after", args: []string{"stop", "-addr", "127.0.0.1:0"}, wantKind: "stop", wantAddr: "127.0.0.1:0"},
		{name: "stop plus target", args: []string{"stop", dir}, wantErr: "at most one"},
		{name: "status and addr after", args: []string{"status", "-addr", "127.0.0.1:0"}, wantKind: "status", wantAddr: "127.0.0.1:0"},
		{name: "status and addr before", args: []string{"-addr", "127.0.0.1:0", "status"}, wantKind: "status", wantAddr: "127.0.0.1:0"},
		{name: "status plus target", args: []string{"status", dir}, wantErr: "at most one"},
		{name: "mock one directory", args: []string{"mock", alpha}, wantKind: "mock", wantMounts: []string{"alpha"}, wantAddr: defaultAddr},
		{name: "mock several directories", args: []string{"mock", alpha, beta}, wantKind: "mock", wantMounts: []string{"alpha", "beta"}, wantAddr: defaultAddr},
		{name: "mock and addr after", args: []string{"mock", alpha, "-addr", "127.0.0.1:0"}, wantKind: "mock", wantMounts: []string{"alpha"}, wantAddr: "127.0.0.1:0"},
		{name: "mock and addr before", args: []string{"-addr", "127.0.0.1:0", "mock", alpha, beta}, wantKind: "mock", wantMounts: []string{"alpha", "beta"}, wantAddr: "127.0.0.1:0"},
		{name: "mock with double dash", args: []string{"mock", "--", alpha, beta}, wantKind: "mock", wantMounts: []string{"alpha", "beta"}, wantAddr: defaultAddr},
		{name: "mock without a directory", args: []string{"mock"}, wantErr: "at least one"},
		{name: "mock a file", args: []string{"mock", file}, wantErr: "not a directory"},
		{name: "mock a hidden directory", args: []string{"mock", hiddenDir}, wantErr: "hidden"},
		{name: "mock duplicate names", args: []string{"mock", dupA, dupB}, wantErr: "both mount"},
		{name: "double dash before mock keeps it a path", args: []string{"--", "mock", alpha}, wantErr: "at most one"},
		{name: "two targets", args: []string{dir, file}, wantErr: "at most one"},
		{name: "missing path", args: []string{"/nope/nope"}, wantErr: "/nope/nope"},
		{name: "directory", args: []string{dir}, wantKind: "serve-root", wantPath: dir, wantAddr: defaultAddr},
		{name: "file", args: []string{file}, wantKind: "serve-file", wantPath: file, wantAddr: defaultAddr},
		{name: "directory and addr", args: []string{"-addr", "127.0.0.1:0", dir}, wantKind: "serve-root", wantPath: dir, wantAddr: "127.0.0.1:0"},
		{name: "addr after file", args: []string{file, "-addr", "127.0.0.1:0"}, wantKind: "serve-file", wantPath: file, wantAddr: "127.0.0.1:0"},
		{name: "addr equals after file", args: []string{file, "-addr=127.0.0.1:0"}, wantKind: "serve-file", wantPath: file, wantAddr: "127.0.0.1:0"},
		{name: "addr without port", args: []string{"-addr", "127.0.0.1", "status"}, wantErr: "missing port"},
		{name: "numeric addr without port", args: []string{"-addr", "8090"}, wantErr: "missing port"},
		{name: "help ignores a bad addr", args: []string{"-addr", "127.0.0.1", "-h"}, wantKind: "help"},
		{name: "hidden file", args: []string{hiddenFile}, wantErr: "hidden"},
		{name: "hidden dir root", args: []string{hiddenDir}, wantKind: "serve-root", wantPath: hiddenDir, wantAddr: defaultAddr},
		{name: "help", args: []string{"-h"}, wantKind: "help"},
		{name: "long help", args: []string{"-help"}, wantKind: "help"},
		{name: "double dash keeps a subcommand name as a path", args: []string{"--", "status"}, wantErr: "status"},
		{name: "double dash keeps a dash name as a path", args: []string{"--", "-weird"}, wantErr: "-weird"},
		{name: "double dash after target", args: []string{dir, "--", "x"}, wantErr: "at most one"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseArgs(c.args)
			if c.wantErr != "" {
				if err == nil {
					t.Fatalf("parseArgs(%q) = %T, want error naming %q", c.args, got, c.wantErr)
				}
				if !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("error %q does not name %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs(%q): %v", c.args, err)
			}
			assertParsedCommand(t, got, c)
		})
	}
}

func assertParsedCommand(t *testing.T, got command, c parseCase) {
	t.Helper()
	switch cmd := got.(type) {
	case helpCommand:
		if c.wantKind != "help" {
			t.Fatalf("command = %T, want %s", got, c.wantKind)
		}
	case statusCommand:
		if c.wantKind != "status" {
			t.Fatalf("command = %T, want %s", got, c.wantKind)
		}
		if cmd.addr != c.wantAddr {
			t.Errorf("addr = %q, want %q", cmd.addr, c.wantAddr)
		}
	case stopCommand:
		if c.wantKind != "stop" {
			t.Fatalf("command = %T, want %s", got, c.wantKind)
		}
		if cmd.addr != c.wantAddr {
			t.Errorf("addr = %q, want %q", cmd.addr, c.wantAddr)
		}
	case serveCommand:
		t.Cleanup(func() { _ = cmd.target.close() })
		if cmd.addr != c.wantAddr {
			t.Errorf("addr = %q, want %q", cmd.addr, c.wantAddr)
		}
		switch tgt := cmd.target.(type) {
		case *servedMock:
			if c.wantKind != "mock" {
				t.Fatalf("target = served mock, want %s", c.wantKind)
			}
			var names []string
			for _, r := range tgt.roots {
				names = append(names, r.name)
			}
			if !slices.Equal(names, c.wantMounts) {
				t.Errorf("mounts = %v, want %v", names, c.wantMounts)
			}
		case *servedRoot:
			if c.wantKind != "serve-root" {
				t.Fatalf("target = served root, want %s", c.wantKind)
			}
			if tgt.path != c.wantPath {
				t.Errorf("root path = %q, want %q", tgt.path, c.wantPath)
			}
		case *servedFile:
			if c.wantKind != "serve-file" {
				t.Fatalf("target = served file, want %s", c.wantKind)
			}
			if tgt.path != c.wantPath {
				t.Errorf("file path = %q, want %q", tgt.path, c.wantPath)
			}
		default:
			t.Fatalf("target = %T", cmd.target)
		}
	default:
		t.Fatalf("command = %T", got)
	}
}
