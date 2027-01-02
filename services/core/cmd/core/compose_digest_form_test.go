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
		"execution_side.go":   "ReceiptDigestForm: signer.HasManagedBackend(parts.Receipts)",
		"compose_verifier.go": "VerdictDigestForm: signer.HasManagedBackend(ring)",
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s does not set the digest form from the composed signer (%q)", file, want)
		}
	}
	// A site that builds a Controller or a Verifier in any other non-test file of the composition must also set the form: wire_worker_ports.go was retired with the case system (EXE-16, A2309), so the guard
	// follows the code and no longer names a file that is gone.
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := f.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		if (strings.Contains(src, "controller.Controller{") && !strings.Contains(src, "ReceiptDigestForm:")) ||
			(strings.Contains(src, "outcomeverifier.Config{") && !strings.Contains(src, "VerdictDigestForm:")) {
			t.Errorf("%s builds a Controller or a Verifier without setting the digest form", name)
		}
	}
}
