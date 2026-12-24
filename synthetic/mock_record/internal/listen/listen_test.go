package listen

import (
	"net"
	"testing"
)

// SYNTHETIC. A861, A862, INV-22: the truth listener is on the benchmark's network only.

func cidr(t testing.TB, s string) net.Addr {
	t.Helper()
	ip, n, err := net.ParseCIDR(s)
	if err != nil {
		t.Fatalf("test address %q: %v", s, err)
	}
	n.IP = ip
	return n
}

func TestPickChoosesTheDatabaseSideOnlyAndFailsClosed(t *testing.T) {
	addrs := []net.Addr{cidr(t, "127.0.0.1/8"), cidr(t, "172.20.0.5/16"), cidr(t, "172.21.0.5/16")}
	for host, want := range map[string]string{"172.21.0.2": "172.21.0.5", "172.20.0.9": "172.20.0.5"} {
		if got, err := pick([]net.IP{net.ParseIP(host)}, addrs); err != nil || got.String() != want {
			t.Fatalf("%s: %v %v", host, got, err)
		}
	}
	for name, ips := range map[string][]net.IP{"on no local network": {net.ParseIP("10.9.9.9")}, "on both": {net.ParseIP("172.20.0.9"), net.ParseIP("172.21.0.9")}} {
		if got, err := pick(ips, addrs); err == nil {
			t.Fatalf("%s: %v", name, got)
		}
	}
}

// An address with no host, or every host, is never opened as it stands: it is bound to the side of the database.
func TestAnUnspecifiedBenchAddressIsBoundBesideTheDatabase(t *testing.T) {
	for _, addr := range []string{":0", "0.0.0.0:0", "[::]:0"} {
		l, err := Bench(addr, "postgres://u:p@127.0.0.1:5432/db?sslmode=disable")
		if err != nil {
			t.Fatalf("%s: %v", addr, err)
		}
		host, _, err := net.SplitHostPort(l.Addr().String())
		_ = l.Close() // opened only to be inspected
		if err != nil || host != "127.0.0.1" {
			t.Fatalf("%s bound to %s", addr, l.Addr())
		}
	}
}

func TestABenchListenerThatCannotBePlacedIsNotOpened(t *testing.T) {
	for name, c := range map[string][2]string{
		"database on no local network": {":0", "postgres://u:p@203.0.113.7:5432/db"},
		"dsn without a host":           {":0", "dbname=db"},
		"address without a port":       {"8109", "postgres://u:p@127.0.0.1:5432/db"},
	} {
		if l, err := Bench(c[0], c[1]); err == nil {
			_ = l.Close()
			t.Fatalf("%s: opened %s", name, l.Addr())
		}
	}
}
