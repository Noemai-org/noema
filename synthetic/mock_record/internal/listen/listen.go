// Package listen opens the truth listener on one network only. mock_record sits on two Docker networks (PERD 65.1): tushe_net, where the runtime reaches it, and bench_net, where the oracle's truth client does.
// A listener on every interface would be reachable from both. The service's own database is on bench_net only, so a truth address with no host is bound to the one local IPv4 address that shares a
// subnet with the database (the pattern of mock_case). If that address cannot be found, or is not unique, nothing is opened: the service refuses to start. SYNTHETIC (A861, A862, INV-22).
package listen

import (
	"errors"
	"fmt"
	"net"
	"net/url"
)

// Bench opens the truth listener. addr is host:port; an empty or unspecified host is replaced by the local address on the side of the database named by dsn.
func Bench(addr, dsn string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("truth address %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); host != "" && (ip == nil || !ip.IsUnspecified()) {
		return net.Listen("tcp", addr)
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("the database address has no host to place the truth listener beside") // the parse error would quote the DSN, which holds a password
	}
	return via(u.Hostname(), port)
}

// via opens a TCP listener on the local IPv4 address in the same subnet as host.
func via(host, port string) (net.Listener, error) {
	ips, err := net.LookupIP(host)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	local, err := pick(ips, addrs)
	if err != nil {
		return nil, fmt.Errorf("bind via %s: %w", host, err)
	}
	return net.Listen("tcp", net.JoinHostPort(local.String(), port))
}

// pick returns the single local IPv4 address whose subnet contains one of ips.
func pick(ips []net.IP, addrs []net.Addr) (net.IP, error) {
	found := map[string]net.IP{}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil {
			continue
		}
		for _, ip := range ips {
			if ip.To4() != nil && n.Contains(ip) {
				found[n.IP.String()] = n.IP
			}
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no local address shares a subnet with %v", ips)
	case 1:
		for _, ip := range found {
			return ip, nil
		}
	}
	return nil, fmt.Errorf("%d local addresses share a subnet with %v; the network is not unambiguous", len(found), ips)
}
