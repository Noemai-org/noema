package main

// SEC-24, A2130, A2016 (REQ-SEC-005; AGENT-15): the composition sets the digest form of a receipt and of a verdict from the signer it composed (platform/signer.HasManagedBackend) and from nothing else, at
// each place a Controller or a Verifier is built. No managed signer is composed today (the credential source of each power is a port with no implementation), so each flag reads false and nothing changes; the
// day one is composed, the flag follows it without another edit. A guard that every site reads it, so a Controller built at a new place cannot silently keep the full form under a managed signer.

import (
	"os"
	"strings"
	"testing"
)

func TestEverySiteThatBuildsAControllerOrAVerifierSetsTheFormFromItsSigner(t *testing.T) {
	for file, want := range map[string]string{
		"execution_side.go":    "ReceiptDigestForm: signer.HasManagedBackend(parts.Receipts)",
		"wire_worker_ports.go": "ReceiptDigestForm: signer.HasManagedBackend(d.Receipts)",
		"compose_verifier.go":  "VerdictDigestForm: signer.HasManagedBackend(ring)",
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s does not set the digest form from the composed signer (%q)", file, want)
		}
	}
}
