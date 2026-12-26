package main

// EXE-16, OD-P-341 (A1071; REQ-EXE-010; AGENT-16; SYNTHETIC): the minimum tier a pack declares on a capability's adapter binding reaches the step the Controller gates. None is ever filled in.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func fixtureDescriptor(t *testing.T, dir, name string) contracts.CapabilityDescriptorV3 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", dir, "capability-descriptor.v3", name))
	if err != nil {
		t.Fatal(err)
	}
	var d contracts.CapabilityDescriptorV3
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return d
}

func TestTheMinimumTierOfTheAdapterBindingReachesTheStep(t *testing.T) {
	for name, want := range map[string]string{"adapter_binding_with_a_minimum_tier.json": "B", "adapter_binding_and_in_set.json": ""} {
		d := fixtureDescriptor(t, "valid", name)
		w := plsWorldOf(t)
		facts, err := factsOf(t, d).StepFacts(plsDeadline(t), string(d.CapabilityId))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		facts.SubjectParam = w.facts.f.SubjectParam
		w.facts.f = facts
		step, err := w.src.Plan(plsDeadline(t), w.grant)
		if err != nil || step.GovernedWrite || step.MinConnectorTier != want || step.ConnectorRef != d.AdapterBinding.ConnectorRef {
			t.Errorf("%s: %+v, %v; want the declared minimum %q", name, step, err, want)
		}
	}
}

func TestTwoMinimumTiersGiveNoStep(t *testing.T) { // the schema refuses the pair; the reader does not choose between them either
	d := fixtureDescriptor(t, "invalid", "two_minimum_tiers.json")
	if got, err := factsOf(t, d).StepFacts(plsDeadline(t), string(d.CapabilityId)); err == nil {
		t.Errorf("got %+v; want an error", got)
	}
}
