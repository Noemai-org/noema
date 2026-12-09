package main

// STM-01 (A943, A984, A891; REQ-CAP-006, REQ-EXE-001, REQ-STM-001; INV-03, INV-14, INV-31): the facts of a plan step that come from the capability's descriptor (v3) are read from it and from
// nowhere else, and the step is a governed write exactly when the descriptor declares `governed_write`. A capability with no descriptor, a duplicate, and a descriptor with no timeout
// are errors, never a default (AGENT-16). The descriptors are values of the generated contract type. All data is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func descriptor(id string, mutate func(*contracts.CapabilityDescriptorV3)) contracts.CapabilityDescriptorV3 {
	d := contracts.CapabilityDescriptorV3{CapabilityId: contracts.CommonV1PackId(id), Limits: &contracts.CapabilityDescriptorV3Limits{TimeoutMs: 4000},
		AdapterBinding: &contracts.CapabilityDescriptorV3AdapterBinding{ConnectorRef: "con_synth", Command: "refund", ParamMap: map[string]string{"amount": "amount"}},
		Idempotency:    &contracts.CapabilityDescriptorV3Idempotency{KeyFields: allKeyFields(), Lookup: "case_system.find_by_idempotency_key"}}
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
	got, err := r.StepFacts(context.Background(), req("fin.guarded"))
	if err != nil || !got.GovernedWrite || got.Governed == nil || *got.Governed != *w {
		t.Fatalf("facts %+v, %v: want a governed step carrying the descriptor's member", got, err)
	}
	plain, err := r.StepFacts(context.Background(), req("fin.plain"))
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
	c, _ := r.StepFacts(context.Background(), req("fin.cond"))
	n, _ := r.StepFacts(context.Background(), req("fin.none"))
	if u, err := factsOf(t, descriptor("fin.undeclared", nil)).StepFacts(context.Background(), req("fin.undeclared")); err != nil || u.Conditional {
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
		if _, err := r.StepFacts(context.Background(), req("fin.a")); err == nil {
			t.Errorf("%s: facts were given", name)
		}
	}
	r := factsOf(t, descriptor("fin.a", nil))
	if _, err := r.StepFacts(context.Background(), req("fin.other")); err == nil {
		t.Error("a capability with no descriptor was given facts")
	}
}

func allKeyFields() []string {
	return []string{"tenant_id", "principal_id", "transaction_id", "logical_action", "reason_code", "policy_scope", "logical_resolution_epoch"}
}

// req is a request the reader can answer: the grant's policy version, an admitted intent with a subject at epoch 2, and the case reason as a param.
func req(id string) stepFactsRequest {
	return stepFactsRequest{CapabilityID: id, PolicyVersion: "pol_synth@3", SubjectRef: "fin.transaction:txn_synth1", Epoch: 2, Params: map[string]any{"reason_code": "CUSTOMER_ESCALATION_REQUEST"}}
}

// REQ-EXE-001, REQ-EXE-012; INV-14; PERD 27.2: the key's fields come from the admitted intent (the subject and the epoch), the grant (the policy id, not its version), the capability
// (the logical action) and the step's case reason; the attempt is never one of them.
func TestTheKeyFieldsComeFromTheIntentTheGrantTheCapabilityAndTheStepsCaseReason(t *testing.T) {
	got, err := factsOf(t, descriptor("fin.a", nil)).StepFacts(context.Background(), req("fin.a"))
	want := controller.KeyFields{TransactionID: "fin.transaction:txn_synth1", LogicalAction: "fin.a", ReasonCode: "CUSTOMER_ESCALATION_REQUEST", PolicyScope: "pol_synth", LogicalResolutionEpoch: "2"}
	if err != nil || got.KeyFields != want {
		t.Fatalf("key fields %+v, %v; want %+v", got.KeyFields, err, want)
	}
	other := req("fin.a")
	other.PolicyVersion = "pol_synth@9"
	again, _ := factsOf(t, descriptor("fin.a", nil)).StepFacts(context.Background(), other)
	if again.KeyFields != want {
		t.Errorf("a new policy version changed the key's scope: %+v", again.KeyFields)
	}
}

// AGENT-16, INV-03: a field the descriptor's key names and the sources cannot give is a refusal, never an empty value; a field the key does not name is left empty.
func TestAKeyFieldWithNoSourceIsRefusedAndAFieldTheKeyDoesNotNameIsEmpty(t *testing.T) {
	r := factsOf(t, descriptor("fin.a", nil))
	for name, mutate := range map[string]func(*stepFactsRequest){
		"no case reason":                     func(q *stepFactsRequest) { q.Params = map[string]any{} },
		"a case reason that is not a string": func(q *stepFactsRequest) { q.Params["reason_code"] = int64(4) },
		"an empty case reason":               func(q *stepFactsRequest) { q.Params["reason_code"] = "" },
		"no subject":                         func(q *stepFactsRequest) { q.SubjectRef = "" },
		"no policy version":                  func(q *stepFactsRequest) { q.PolicyVersion = "" },
		"a policy with no id":                func(q *stepFactsRequest) { q.PolicyVersion = "@3" },
		"a policy with no version":           func(q *stepFactsRequest) { q.PolicyVersion = "pol_synth" },
		"epoch zero":                         func(q *stepFactsRequest) { q.Epoch = 0 },
	} {
		q := req("fin.a")
		q.Params = map[string]any{"reason_code": "CUSTOMER_ESCALATION_REQUEST"}
		mutate(&q)
		if got, err := r.StepFacts(context.Background(), q); err == nil {
			t.Errorf("%s: key fields %+v were given", name, got.KeyFields)
		}
	}
	bare := factsOf(t, descriptor("fin.b", func(d *contracts.CapabilityDescriptorV3) {
		d.Idempotency.KeyFields = []string{"tenant_id", "principal_id", "logical_action", "policy_scope", "logical_resolution_epoch"}
	}))
	q := req("fin.b")
	q.SubjectRef, q.Params = "", nil
	got, err := bare.StepFacts(context.Background(), q)
	if err != nil || got.KeyFields.TransactionID != "" || got.KeyFields.ReasonCode != "" || got.KeyFields.LogicalAction != "fin.b" {
		t.Fatalf("a key that names no subject and no reason gave %+v, %v", got.KeyFields, err)
	}
	for name, mutate := range map[string]func(*contracts.CapabilityDescriptorV3){
		"no idempotency":   func(d *contracts.CapabilityDescriptorV3) { d.Idempotency = nil },
		"an unknown field": func(d *contracts.CapabilityDescriptorV3) { d.Idempotency.KeyFields = append(allKeyFields(), "attempt") },
	} {
		if _, err := factsOf(t, descriptor("fin.c", mutate)).StepFacts(context.Background(), req("fin.c")); err == nil {
			t.Errorf("%s: facts were given", name)
		}
	}
}
