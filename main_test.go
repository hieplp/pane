package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

	cases := []struct {
		name string
		args []string
		// wantErr is a substring the error must name.
		wantErr         string
		wantDir         string
		wantFile        string
		wantAddr        string
		wantStatus      bool
		wantStop        bool
		wantHelpCommand bool
	}{
		{name: "no target serves cwd", args: nil, wantDir: ".", wantAddr: defaultAddr},
		{name: "addr only serves cwd", args: []string{"-addr", "127.0.0.1:0"}, wantDir: ".", wantAddr: "127.0.0.1:0"},
		{name: "help command", args: []string{"help"}, wantHelpCommand: true},
		{name: "help plus target", args: []string{"help", dir}, wantErr: "at most one"},
		{name: "status", args: []string{"status"}, wantStatus: true, wantAddr: defaultAddr},
		{name: "stop", args: []string{"stop"}, wantStop: true, wantAddr: defaultAddr},
		{name: "stop and addr after", args: []string{"stop", "-addr", "127.0.0.1:0"}, wantStop: true, wantAddr: "127.0.0.1:0"},
		{name: "stop plus target", args: []string{"stop", dir}, wantErr: "at most one"},
		{name: "status and addr after", args: []string{"status", "-addr", "127.0.0.1:0"}, wantStatus: true, wantAddr: "127.0.0.1:0"},
		{name: "status and addr before", args: []string{"-addr", "127.0.0.1:0", "status"}, wantStatus: true, wantAddr: "127.0.0.1:0"},
		{name: "status plus target", args: []string{"status", dir}, wantErr: "at most one"},
		{name: "two targets", args: []string{dir, file}, wantErr: "at most one"},
		{name: "missing path", args: []string{"/nope/nope"}, wantErr: "/nope/nope"},
		{name: "directory", args: []string{dir}, wantDir: dir, wantAddr: defaultAddr},
		{name: "file", args: []string{file}, wantFile: file, wantAddr: defaultAddr},
		{name: "directory and addr", args: []string{"-addr", "127.0.0.1:0", dir}, wantDir: dir, wantAddr: "127.0.0.1:0"},
		{name: "addr after file", args: []string{file, "-addr", "127.0.0.1:0"}, wantFile: file, wantAddr: "127.0.0.1:0"},
		{name: "addr equals after file", args: []string{file, "-addr=127.0.0.1:0"}, wantFile: file, wantAddr: "127.0.0.1:0"},
		{name: "hidden file", args: []string{hiddenFile}, wantErr: "hidden"},
		{name: "help", args: []string{"-h"}, wantHelpCommand: true},
		{name: "long help", args: []string{"-help"}, wantHelpCommand: true},
		{name: "double dash keeps a subcommand name as a path", args: []string{"--", "status"}, wantErr: "status"},
		{name: "double dash keeps a dash name as a path", args: []string{"--", "-weird"}, wantErr: "-weird"},
		{name: "double dash after target", args: []string{dir, "--", "x"}, wantErr: "at most one"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseArgs(c.args)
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
			if got.file != c.wantFile {
				t.Errorf("file = %q, want %q", got.file, c.wantFile)
			}
			if got.status != c.wantStatus {
				t.Errorf("status = %v, want %v", got.status, c.wantStatus)
			}
			if got.stop != c.wantStop {
				t.Errorf("stop = %v, want %v", got.stop, c.wantStop)
			}
			if got.help != c.wantHelpCommand {
				t.Errorf("help = %v, want %v", got.help, c.wantHelpCommand)
			}
			if got.addr != c.wantAddr {
				t.Errorf("addr = %q, want %q", got.addr, c.wantAddr)
			}
		})
	}
}

func TestURLHost(t *testing.T) {
	const wildcard = "100.64.0.1"
	cases := []struct{ in, want string }{
		{"127.0.0.1:8090", "127.0.0.1:8090"},
		{":8090", wildcard + ":8090"},
		{"0.0.0.0:8090", wildcard + ":8090"},
		{"[::]:8090", wildcard + ":8090"},
	}
	for _, c := range cases {
		if got := urlHost(c.in, wildcard); got != c.want {
			t.Errorf("urlHost(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIsTailnetIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"100.64.0.1", true},
		{"100.79.39.117", true},
		{"100.127.255.254", true},
		{"100.63.255.255", false},
		{"100.128.0.0", false},
		{"192.168.1.1", false},
		{"::1", false},
	}
	for _, c := range cases {
		if got := isTailnetIP(net.ParseIP(c.ip)); got != c.want {
			t.Errorf("isTailnetIP(%q) = %v, want %v", c.ip, got, c.want)
		}
	}
}

func TestPlainTextName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"notes.md", true},
		{"NOTES.MD", true},
		{"report.weird", true},
		{"README", true},
		{"page.html", false},
		{"style.css", false},
	}
	for _, c := range cases {
		if got := plainTextName(c.name); got != c.want {
			t.Errorf("plainTextName(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}
