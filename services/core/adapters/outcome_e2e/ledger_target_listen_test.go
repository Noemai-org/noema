package outcomee2e_test

import "testing"

// noema#525, REQ-TST-001: the harness reads the addresses the process bound and refuses any that is not a bound loopback port.
func TestTheHarnessReadsOnlyBoundLoopbackAddressesFromTheTargetsLog(t *testing.T) {
	line := func(runtime, bench string) string {
		return "2026/12/27 09:00:00 INFO mock_ledger (SYNTHETIC) listening runtime=" + runtime + " bench=" + bench + "\n"
	}
	if r, b, ok, err := parseListening("noise\n" + line("127.0.0.1:40001", "127.0.0.1:40002")); err != nil || !ok || r != "127.0.0.1:40001" || b != "127.0.0.1:40002" {
		t.Fatalf("%q %q %v %v", r, b, ok, err)
	}
	if _, _, ok, err := parseListening("2026/12/27 09:00:00 INFO starting\n"); ok || err != nil {
		t.Fatalf("a log with no such line: %v %v", ok, err)
	}
	for name, bad := range map[string]string{"another interface": line("0.0.0.0:40001", "127.0.0.1:40002"), "port 0": line("127.0.0.1:40001", "127.0.0.1:0"), "IPv6 any": line("[::]:40001", "127.0.0.1:40002"),
		"no port": line("127.0.0.1", "127.0.0.1:40002")} {
		if _, _, ok, err := parseListening(bad); ok || err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
