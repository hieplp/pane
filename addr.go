package main

import (
	"net"
	"os"
)

// defaultAddr binds every interface; on a tailnet host that is the tailnet
// address plus loopback (ADR-0002: no Serve mount, no TLS).
const defaultAddr = "0.0.0.0:8090"

// urlHost replaces a wildcard listen address with the default host a browser
// can open.
func urlHost(addr string) string {
	return hostFor(addr, defaultHost())
}

// dialAddr turns a listen address into one a client can dial: wildcard hosts
// become loopback.
func dialAddr(addr string) string {
	return hostFor(addr, "127.0.0.1")
}

// hostFor replaces a wildcard listen address with the given host.
func hostFor(addr, wildcard string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = wildcard
	}
	return net.JoinHostPort(host, port)
}

// defaultHost is the tailnet IPv4 address when there is one: it needs no DNS
// and is reachable from every device on the tailnet. It falls back to the host
// name, then to localhost.
func defaultHost() string {
	if ip := tailnetIP(); ip != "" {
		return ip
	}
	if name, err := os.Hostname(); err == nil {
		return name
	}
	return "localhost"
}

// tailnetIP returns this host's Tailscale IPv4 address, or "" when it has
// none. Tailscale allocates from the 100.64.0.0/10 shared address range.
func tailnetIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		if isTailnetIP(ipnet.IP) {
			return ipnet.IP.To4().String()
		}
	}
	return ""
}

func isTailnetIP(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] < 128
}

// isLocalAddr reports whether addr names an interface of this host, so a
// status PID can be signalled locally. localhost always counts.
func isLocalAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.Equal(ip) {
			return true
		}
	}
	return false
}
