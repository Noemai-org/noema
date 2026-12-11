package listen

// A959 (INV-22): the truth listener never defaults to every address. It binds either where a setting says, or beside a host that is on bench_net only.

import (
	"net"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestTheBenchListenerRefusesToStartWithoutASetting(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"nothing set":            {},
		"only a port":            {"MOCK_DESTINATION_BENCH_PORT": "0"},
		"an address and a host":  {"MOCK_DESTINATION_BENCH_ADDR": "127.0.0.1:0", "MOCK_DESTINATION_BENCH_BIND_VIA": "localhost"},
		"both address settings":  {"MOCK_DESTINATION_BENCH_ADDR": "127.0.0.1:0", "MOCK_DESTINATION_BENCH_LISTEN": "127.0.0.1:0"},
		"a host that has no net": {"MOCK_DESTINATION_BENCH_BIND_VIA": "192.0.2.1", "MOCK_DESTINATION_BENCH_PORT": "0"},
	} {
		if ln, err := Bench(env(m)); err == nil {
			_ = ln.Close()
			t.Errorf("%s: it started on %s", name, ln.Addr())
		}
	}
}

func TestTheBenchListenerBindsWhereItIsTold(t *testing.T) {
	for _, m := range []map[string]string{
		{"MOCK_DESTINATION_BENCH_ADDR": "127.0.0.1:0"},
		{"MOCK_DESTINATION_BENCH_LISTEN": "127.0.0.1:0"},
		{"MOCK_DESTINATION_BENCH_BIND_VIA": "127.0.0.1", "MOCK_DESTINATION_BENCH_PORT": "0"},
	} {
		ln, err := Bench(env(m))
		if err != nil {
			t.Fatalf("%v: %v", m, err)
		}
		if a, _ := ln.Addr().(*net.TCPAddr); a == nil || !a.IP.IsLoopback() {
			t.Errorf("%v: bound to %s", m, ln.Addr())
		}
		_ = ln.Close()
	}
}

func TestPickRefusesAnAmbiguousOrAbsentNetwork(t *testing.T) {
	cidr := func(s string) net.Addr {
		ip, n, _ := net.ParseCIDR(s)
		n.IP = ip
		return n
	}
	addrs := []net.Addr{cidr("10.1.0.2/24"), cidr("10.2.0.2/24")}
	if got, err := Pick([]net.IP{net.ParseIP("10.2.0.9")}, addrs); err != nil || got.String() != "10.2.0.2" {
		t.Fatalf("pick: %v %v", got, err)
	}
	for _, ips := range [][]net.IP{{net.ParseIP("10.3.0.9")}, {net.ParseIP("10.1.0.9"), net.ParseIP("10.2.0.9")}} {
		if got, err := Pick(ips, addrs); err == nil {
			t.Errorf("%v: picked %v", ips, got)
		}
	}
}
