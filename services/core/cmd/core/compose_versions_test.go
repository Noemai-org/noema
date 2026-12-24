package main

// A1425 (GW1; REQ-RES-001; INV-17, INV-19): the evidence reader's version port is built only when the governed settings are given.

import "testing"

func TestNoGovernedSettingsGiveNoVersionPort(t *testing.T) {
	v, err := versionsFrom(func(string) string { return "" }, nil)
	if err != nil || v != nil {
		t.Fatalf("with no governed settings: %v %v, want none", v, err)
	}
}
