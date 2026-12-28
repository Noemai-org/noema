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
		AdapterBinding: &contracts.CapabilityDescriptorV3AdapterBinding{ConnectorRef: "con_synth", Command: "reverse", ParamMap: map[string]string{"amount": "amount"}}}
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
	r := factsOf(t, descriptor("x.guarded", func(d *contracts.CapabilityDescriptorV3) { d.GovernedWrite = w }), descriptor("x.plain", nil))
	got, err := r.StepFacts(context.Background(), "x.guarded")
	if err != nil || !got.GovernedWrite || got.Governed == nil || *got.Governed != *w {
		t.Fatalf("facts %+v, %v: want a governed step carrying the descriptor's member", got, err)
	}
	plain, err := r.StepFacts(context.Background(), "x.plain")
	if err != nil || plain.GovernedWrite || plain.Governed != nil {
		t.Fatalf("facts %+v, %v: want a step that is not governed", plain, err)
	}
}

func TestTheTimeoutTheAdapterAndTheConditionalFlagComeFromTheDescriptor(t *testing.T) {
	cond := contracts.EnumsV1ConcurrencyControlCONDITIONALWRITE
	none := contracts.EnumsV1ConcurrencyControlNONE
	r := factsOf(t,
		descriptor("x.cond", func(d *contracts.CapabilityDescriptorV3) { d.ConcurrencyControl = &cond }),
		descriptor("x.none", func(d *contracts.CapabilityDescriptorV3) {
			d.ConcurrencyControl = &none
			d.AdapterBinding = nil
			d.Limits.TimeoutMs = 9000
		}))
	c, _ := r.StepFacts(context.Background(), "x.cond")
	n, _ := r.StepFacts(context.Background(), "x.none")
	if u, err := factsOf(t, descriptor("x.undeclared", nil)).StepFacts(context.Background(), "x.undeclared"); err != nil || u.Conditional {
		t.Fatalf("a descriptor that declares no concurrency control gave %+v, %v; want a step that is not conditional", u, err)
	}
	if !c.Conditional || !c.AdapterExists || c.TimeoutMS != 4000 || n.Conditional || n.AdapterExists || n.TimeoutMS != 9000 {
		t.Fatalf("conditional %+v, none %+v", c, n)
	}
}

func TestADescriptorWithNoTimeoutAnUnknownCapabilityAndADuplicateAreErrorsNotDefaults(t *testing.T) {
	if _, err := stepFactsFromDescriptors([]contracts.CapabilityDescriptorV3{descriptor("x.a", nil), descriptor("x.a", nil)}); err == nil {
		t.Error("a duplicate capability was accepted")
	}
	for name, mutate := range map[string]func(*contracts.CapabilityDescriptorV3){
		"no limits":     func(d *contracts.CapabilityDescriptorV3) { d.Limits = nil },
		"zero timeout":  func(d *contracts.CapabilityDescriptorV3) { d.Limits.TimeoutMs = 0 },
		"negative time": func(d *contracts.CapabilityDescriptorV3) { d.Limits.TimeoutMs = -1 },
	} {
		r := factsOf(t, descriptor("x.a", mutate))
		if _, err := r.StepFacts(context.Background(), "x.a"); err == nil {
			t.Errorf("%s: facts were given", name)
		}
	}
	r := factsOf(t, descriptor("x.a", nil))
	if _, err := r.StepFacts(context.Background(), "x.other"); err == nil {
		t.Error("a capability with no descriptor was given facts")
	}
}

// A916, A1046; REQ-EXE-001, REQ-STM-001: a governed write's key subject is the step parameter its descriptor's slot key names; a write that is not governed names none.
func TestAGovernedStepNamesTheSubjectParameterOfItsSlotKey(t *testing.T) {
	w := governed()
	r := factsOf(t, descriptor("x.guarded", func(d *contracts.CapabilityDescriptorV3) { d.GovernedWrite = w }), descriptor("x.plain", nil))
	got, err := r.StepFacts(context.Background(), "x.guarded")
	if err != nil || got.SubjectParam != string(w.SlotKey.Subject) {
		t.Fatalf("facts %+v, %v: want the subject parameter %q", got, err, w.SlotKey.Subject)
	}
	plain, err := r.StepFacts(context.Background(), "x.plain")
	if err != nil || plain.SubjectParam != "" {
		t.Fatalf("facts %+v, %v: a step that is not governed names no subject parameter", plain, err)
	}
}

// A1405 (REQ-EXE-010, EXE-15): the step facts of a capability carry its descriptor's connector and command, so the tier gate can read the qualification the write is bound to. Without them E5
// refuses every governed write as a binding mismatch, because the step has no connector.
func TestTheStepFactsCarryTheDescriptorsConnectorAndCommand(t *testing.T) {
	f, err := stepFactsFromDescriptors([]contracts.CapabilityDescriptorV3{descriptor("cap_a", nil)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.StepFacts(context.Background(), "cap_a")
	if err != nil || got.ConnectorRef != "con_synth" || got.ConnectorCommand != "reverse" {
		t.Fatalf("the connector and command are not the descriptor's: %+v %v", got, err)
	}
	d := descriptor("cap_b", func(d *contracts.CapabilityDescriptorV3) { d.AdapterBinding = nil })
	f2, _ := stepFactsFromDescriptors([]contracts.CapabilityDescriptorV3{d})
	if got, err := f2.StepFacts(context.Background(), "cap_b"); err != nil || got.ConnectorRef != "" || got.ConnectorCommand != "" {
		t.Fatalf("no binding, no connector: %+v %v", got, err)
	}
}

// A1405 (A1207 (5)): the step facts carry the descriptor's revalidation read names in the declared order, so a failed revalidation names the first changed fact.
func TestTheStepFactsCarryTheDescriptorsRevalidationReadNamesInOrder(t *testing.T) {
	d := descriptor("cap_r", func(d *contracts.CapabilityDescriptorV3) {
		reads := []contracts.CapabilityDescriptorV3RevalidationReadsItem{{Name: "case_status"}, {Name: "ownership"}}
		d.RevalidationReads = &reads
	})
	f, err := stepFactsFromDescriptors([]contracts.CapabilityDescriptorV3{d})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.StepFacts(context.Background(), "cap_r")
	if err != nil || len(got.RevalidationReads) != 2 || got.RevalidationReads[0] != "case_status" || got.RevalidationReads[1] != "ownership" {
		t.Fatalf("the read names are not the descriptor's: %+v %v", got.RevalidationReads, err)
	}
}
