package main

// A2285 (REQ-TRU-017; SoT v1.18 §39 "Fail closed"; AGENT-16; SYNTHETIC): the composed Trust always asks whether a capability of the plan has a mode setting, over the tenants' own Trust logins.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
)

func TestA2285TheComposedTrustAsksForTheModeSetting(t *testing.T) {
	p, closer, err := buildT(t, trustEnv(t), emptyRecord{}, fullAdapters(), &loaded{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	s, ok := p.Service.Modes.(*modegate.Settings)
	if !ok || s == nil {
		t.Fatalf("Modes is %T: a capability with no mode setting would be refused with a log line alone", p.Service.Modes)
	}
	if _, err := s.HasMode(t.Context(), "ten_none", "tst.cap.example_write"); err == nil {
		t.Error("a tenant with no login was answered")
	}
}
