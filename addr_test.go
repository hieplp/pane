package main

import (
	"net"
	"testing"
)

func TestHostFor(t *testing.T) {
	const wildcard = "100.64.0.1"
	cases := []struct{ in, want string }{
		{"127.0.0.1:8090", "127.0.0.1:8090"},
		{":8090", wildcard + ":8090"},
		{"0.0.0.0:8090", wildcard + ":8090"},
		{"[::]:8090", wildcard + ":8090"},
	}
	for _, c := range cases {
		if got := hostFor(c.in, wildcard); got != c.want {
			t.Errorf("hostFor(%q) = %q, want %q", c.in, got, c.want)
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

func TestDialAddr(t *testing.T) {
	cases := []struct{ in, want string }{
		{"0.0.0.0:8090", "127.0.0.1:8090"},
		{":8090", "127.0.0.1:8090"},
		{"[::]:8090", "127.0.0.1:8090"},
		{"127.0.0.1:8090", "127.0.0.1:8090"},
		{"100.64.0.1:8090", "100.64.0.1:8090"},
	}
	for _, c := range cases {
		if got := dialAddr(c.in); got != c.want {
			t.Errorf("dialAddr(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIsLocalAddr(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"127.0.0.1:8090", true},
		{"[::1]:8090", true},
		{"localhost:8090", true},
		{"203.0.113.1:8090", false},
	}
	for _, c := range cases {
		if got := isLocalAddr(c.in); got != c.want {
			t.Errorf("isLocalAddr(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestIsLocalAddrHostInterface(t *testing.T) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Skip(err)
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}
		if got := isLocalAddr(net.JoinHostPort(ipnet.IP.String(), "8090")); !got {
			t.Errorf("isLocalAddr(%s) = false, want true for a local interface", ipnet.IP)
		}
		return
	}
	t.Skip("no non-loopback interface")
}
