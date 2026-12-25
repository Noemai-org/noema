package main

// EXE-18 (INV-12, AGENT-10, REQ-TRU-017; A2209, the review finding on noema#1628): who sets a tenant's first modes is what the operator's identity provider signed, never what the command line says. SYNTHETIC.

import (
	"strings"
	"testing"
)

func TestTheCommandLineCannotNameTheOperator(t *testing.T) {
	if _, ok := parseArgs(append(without(goodArgs(), "--operator"), "--operator", "provisioner_1")); ok {
		t.Error("an operator named by an argument was accepted: nothing shows who that is")
	}
	if strings.Contains(usage, "--operator NAME") {
		t.Error("the usage asks for the name of an operator")
	}
}
