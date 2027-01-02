package main

import "testing"

// REL-03 (the audit's red in noema#1987): two calls of a "free port" helper can hand out the same port when the first listener is closed before the second one opens. Several addresses a test
// needs together are taken while every listener is still open, so they differ by construction. SYNTHETIC loopback ports only.
func TestSeveralFreeAddressesAreDistinct(t *testing.T) {
	for round := 0; round < 200; round++ {
		addrs := rcvFreeAddrs(t, 8)
		seen := map[string]bool{}
		for _, a := range addrs {
			if seen[a] {
				t.Fatalf("round %d: %s was handed out twice in %v", round, a, addrs)
			}
			seen[a] = true
		}
		if len(addrs) != 8 {
			t.Fatalf("round %d: %d addresses, want 8", round, len(addrs))
		}
	}
}
