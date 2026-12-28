// Package listen opens the control listener on one network only. The proxy sits on two Docker networks (PERD §65.1):
// tushe_net, where the core reaches the data plane, and bench_net, where the benchmark runner reaches the control
// API. A listener on every interface would be reachable from both, so the control listener is bound to the one
// local address that shares a subnet with a host known to be on bench_net only. If that address cannot be found,
// or is not unique, nothing is opened: the proxy refuses to start.
package listen

import (
	"fmt"
	"net"
)

// Via opens a TCP listener on the local IPv4 address in the same subnet as host.
func Via(host, port string) (net.Listener, error) {
	local, err := Local(host)
	if err != nil {
		return nil, err
	}
	return net.Listen("tcp", net.JoinHostPort(local.String(), port))
}

// Local is the single local IPv4 address in the same subnet as host.
func Local(host string) (net.IP, error) {
	ips, err := net.LookupIP(host)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	local, err := Pick(ips, addrs)
	if err != nil {
		return nil, fmt.Errorf("bind via %s: %w", host, err)
	}
	return local, nil
}

// Pick returns the single local IPv4 address whose subnet contains one of ips.
func Pick(ips []net.IP, addrs []net.Addr) (net.IP, error) {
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
