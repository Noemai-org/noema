package main

// STM-01 (A943, A984, A891; REQ-CAP-006, REQ-EXE-001, REQ-STM-001; INV-03, INV-14, INV-31): the facts of a plan step that come from the capability's descriptor (v3) are read from it and from
// nowhere else, and the step is a governed write exactly when the descriptor declares `governed_write`. A capability with no descriptor, a duplicate, and a descriptor with no timeout
// are errors, never a default (AGENT-16). The descriptors are values of the generated contract type. All data is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func descriptor(id string, mutate func(*contracts.CapabilityDescriptorV3)) contracts.CapabilityDescriptorV3 {
	d := contracts.CapabilityDescriptorV3{CapabilityId: contracts.CommonV1PackId(id), Limits: &contracts.CapabilityDescriptorV3Limits{TimeoutMs: 4000},
		AdapterBinding: &contracts.CapabilityDescriptorV3AdapterBinding{ConnectorRef: "con_synth", Command: "refund", ParamMap: map[string]string{"amount": "amount"}}}
	if mutate != nil {
		mutate(&d)
	}
	return d
}

func governed() *contracts.CapabilityDescriptorV3GovernedWrite {
	return &contracts.CapabilityDescriptorV3GovernedWrite{Archetype: contracts.CapabilityDescriptorV3GovernedWriteArchetypeCOMPENSATING,
		SlotKey:          contracts.CapabilityDescriptorV3GovernedWriteSlotKey{Family: "fin", Subject: "transaction"},
		MinConnectorTier: contracts.CapabilityDescriptorV3GovernedWriteMinConnectorTierA, BlindSpot: "synthetic blind spot"}
}

func factsOf(t *testing.T, ds ...contracts.CapabilityDescriptorV3) planStepFactsReader {
	t.Helper()
	r, err := stepFactsFromDescriptors(ds)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAGovernedCapabilityGivesAGovernedStepAndKeepsItsDescriptorsMember(t *testing.T) {
	w := governed()
	r := factsOf(t, descriptor("fin.guarded", func(d *contracts.CapabilityDescriptorV3) { d.GovernedWrite = w }), descriptor("fin.plain", nil))
	got, err := r.StepFacts(context.Background(), "fin.guarded")
	if err != nil || !got.GovernedWrite || got.Governed == nil || *got.Governed != *w {
		t.Fatalf("facts %+v, %v: want a governed step carrying the descriptor's member", got, err)
	}
	plain, err := r.StepFacts(context.Background(), "fin.plain")
	if err != nil || plain.GovernedWrite || plain.Governed != nil {
		t.Fatalf("facts %+v, %v: want a step that is not governed", plain, err)
	}
}

func TestTheTimeoutTheAdapterAndTheConditionalFlagComeFromTheDescriptor(t *testing.T) {
	cond := contracts.EnumsV1ConcurrencyControlCONDITIONALWRITE
	none := contracts.EnumsV1ConcurrencyControlNONE
	r := factsOf(t,
		descriptor("fin.cond", func(d *contracts.CapabilityDescriptorV3) { d.ConcurrencyControl = &cond }),
		descriptor("fin.none", func(d *contracts.CapabilityDescriptorV3) {
			d.ConcurrencyControl = &none
			d.AdapterBinding = nil
			d.Limits.TimeoutMs = 9000
		}))
	c, _ := r.StepFacts(context.Background(), "fin.cond")
	n, _ := r.StepFacts(context.Background(), "fin.none")
	if u, err := factsOf(t, descriptor("fin.undeclared", nil)).StepFacts(context.Background(), "fin.undeclared"); err != nil || u.Conditional {
		t.Fatalf("a descriptor that declares no concurrency control gave %+v, %v; want a step that is not conditional", u, err)
	}
	if !c.Conditional || !c.AdapterExists || c.TimeoutMS != 4000 || n.Conditional || n.AdapterExists || n.TimeoutMS != 9000 {
		t.Fatalf("conditional %+v, none %+v", c, n)
	}
}

func TestADescriptorWithNoTimeoutAnUnknownCapabilityAndADuplicateAreErrorsNotDefaults(t *testing.T) {
	if _, err := stepFactsFromDescriptors([]contracts.CapabilityDescriptorV3{descriptor("fin.a", nil), descriptor("fin.a", nil)}); err == nil {
		t.Error("a duplicate capability was accepted")
	}
	for name, mutate := range map[string]func(*contracts.CapabilityDescriptorV3){
		"no limits":     func(d *contracts.CapabilityDescriptorV3) { d.Limits = nil },
		"zero timeout":  func(d *contracts.CapabilityDescriptorV3) { d.Limits.TimeoutMs = 0 },
		"negative time": func(d *contracts.CapabilityDescriptorV3) { d.Limits.TimeoutMs = -1 },
	} {
		r := factsOf(t, descriptor("fin.a", mutate))
		if _, err := r.StepFacts(context.Background(), "fin.a"); err == nil {
			t.Errorf("%s: facts were given", name)
		}
	}
	r := factsOf(t, descriptor("fin.a", nil))
	if _, err := r.StepFacts(context.Background(), "fin.other"); err == nil {
		t.Error("a capability with no descriptor was given facts")
	}
}

// A916, A1046; REQ-EXE-001, REQ-STM-001: a governed write's key subject is the step parameter its descriptor's slot key names; a write that is not governed names none.
func TestAGovernedStepNamesTheSubjectParameterOfItsSlotKey(t *testing.T) {
	w := governed()
	r := factsOf(t, descriptor("fin.guarded", func(d *contracts.CapabilityDescriptorV3) { d.GovernedWrite = w }), descriptor("fin.plain", nil))
	got, err := r.StepFacts(context.Background(), "fin.guarded")
	if err != nil || got.SubjectParam != string(w.SlotKey.Subject) {
		t.Fatalf("facts %+v, %v: want the subject parameter %q", got, err, w.SlotKey.Subject)
	}
	plain, err := r.StepFacts(context.Background(), "fin.plain")
	if err != nil || plain.SubjectParam != "" {
		t.Fatalf("facts %+v, %v: a step that is not governed names no subject parameter", plain, err)
	}
}
