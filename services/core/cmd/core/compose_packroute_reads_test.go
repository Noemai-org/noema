package main

// TRU-19 (A1161; N16; REQ-TRU-016, REQ-TRU-012, REQ-CAP-006, REQ-EXE-009; INV-12, INV-14, INV-16, INV-37; AGENT-13): the reads a capability needs, each against the pack of the tenant's set
// that declares it: the slot of a governed step and its step params (the write path), the evidence scope (evidence) and the declared rate (Trust). SYNTHETIC packs as in
// compose_packroute_test.go.

import (
	"context"
	"errors"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// A1161, A1116, REQ-CAP-006, REQ-EXE-009, INV-37 (write path): the slot of a governed step is read from the pack that declares the step's capability, for the tenant of the snapshot. The
// acct capability is governed and gets acct's own family; the fin capability declares none and gets no slot; a tenant not bound to acct is refused for the acct capability, never given
// another pack's answer.
func TestTheSlotOfAGovernedStepIsReadFromThePackThatDeclaresItsCapability(t *testing.T) {
	t.Parallel()
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	inner := &innerSteps{}
	steps := routedSlotSteps{Inner: inner, Router: r}
	ctx := context.Background()
	got, err := steps.StepFacts(ctx, trustport.SealedSnapshot{TenantID: "ten_aa"}, intake.RecordStep{CapabilityID: routeAcctCap, TargetRef: "acct.contact:C1"})
	if err != nil || got.Slot == nil || got.Slot.Family != "acct.slot.contact_channel" || got.Slot.Epoch != firstSlotEpoch {
		t.Fatalf("the acct step: slot %+v, err %v", got.Slot, err)
	}
	got, err = steps.StepFacts(ctx, trustport.SealedSnapshot{TenantID: "ten_aa"}, intake.RecordStep{CapabilityID: routeFinCap, TargetRef: firstPackID("account:A1")})
	if err != nil || got.Slot != nil {
		t.Fatalf("the fin step has no slot: %+v, err %v", got.Slot, err)
	}
	if _, err := steps.StepFacts(ctx, trustport.SealedSnapshot{TenantID: "ten_bb"}, intake.RecordStep{CapabilityID: routeAcctCap, TargetRef: "acct.contact:C1"}); !errors.Is(err, errPackRouteUnknown) {
		t.Fatalf("a tenant not bound to acct: got %v, want errPackRouteUnknown", err)
	}
	if len(inner.got) != 2 {
		t.Fatalf("the inner source was asked %d times, want the two steps that were routed", len(inner.got))
	}
}

// A1161, A774 (write path): the plan params a capability's outcome binding discloses are read from the pack that declares the capability. fin binds params of its routing capability;
// acct binds its subject parameter (GW1 run 33: the subject comes from the step, not from an intent subject slot), and a capability of acct is never answered with fin's.
func TestTheStepParamsOfACapabilityAreReadFromThePackThatDeclaresIt(t *testing.T) {
	t.Parallel()
	withParams := membersOf(workItemsVerified(t)) // no write of the shipped pack binds a plan param
	r, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"fin@1": withParams, "acct@1": routeAcctMembers(t)}),
		"ten_bb": routeSet(t, map[string]map[string][]byte{"fin@1": withParams})})
	if err != nil {
		t.Fatal(err)
	}
	first, err := r.StepParamsOf("ten_aa", tstRoute)
	if err != nil || len(first) != 2 || first["case_id"] == "" || first["owner_queue"] == "" {
		t.Fatalf("fin's binding: %v, err %v", first, err)
	}
	acct, err := r.StepParamsOf("ten_aa", routeAcctCap)
	if err != nil || len(acct) != 1 || acct["subject_ref"] != "VERBATIM" {
		t.Fatalf("acct binds its subject parameter and the receipt keeps it as it is, as the verifier reads the subject from it (run 35): %v, err %v", acct, err)
	}
	if _, err := r.StepParamsOf("ten_bb", routeAcctCap); !errors.Is(err, errPackRouteUnknown) {
		t.Fatalf("an unbound capability: %v", err)
	}
}

// A1161, A438 (evidence): the evidence scope a capability is read against is the descriptors of the pack that declares it. fin describes fin's entities and acct acct's, and neither holds
// the other's.
func TestTheEvidenceScopeOfACapabilityIsReadFromThePackThatDeclaresIt(t *testing.T) {
	t.Parallel()
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	first, err := r.EvidenceScopeOf("ten_aa", routeFinCap)
	if err != nil {
		t.Fatal(err)
	}
	acct, err := r.EvidenceScopeOf("ten_aa", routeAcctCap)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := first.Entities["account"]; !ok {
		t.Fatalf("fin's scope lacks its own entity: %v", first.Entities)
	}
	if _, ok := acct.Entities["profile"]; !ok {
		t.Fatalf("acct's scope lacks its own entity: %v", acct.Entities)
	}
	if _, ok := first.Entities["profile"]; ok {
		t.Fatal("fin's scope holds an acct entity")
	}
	if _, ok := acct.Entities["account"]; ok {
		t.Fatal("acct's scope holds a fin entity")
	}
}

// A1161, REQ-TRU-012 (Trust): the rate a capability declares is read from the pack that declares it. The fin read is the fin pack's own; the acct pack, a governed pack, is carried since GW1 and answers
// for its own capability and never from another pack.
func TestTheRateOfACapabilityIsReadFromThePackThatDeclaresItAndTrustRefusesAPackItCannotDecode(t *testing.T) {
	t.Parallel()
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	rp, err := r.PackOfCapability("ten_aa", r4Governed(t))
	if err != nil {
		t.Fatal(err)
	}
	p, err := rp.TrustPack()
	if err != nil {
		t.Fatal(err)
	}
	wantLimit, wantDeclared := p.RatePerPrincipalPerHour(r4Governed(t))
	limit, declared, err := r.RateOf("ten_aa", r4Governed(t))
	if err != nil || !wantDeclared || limit != wantLimit || declared != wantDeclared {
		t.Fatalf("fin rate %d/%v (want %d/%v), err %v", limit, declared, wantLimit, wantDeclared, err)
	}
	if _, _, err := r.RateOf("ten_aa", routeAcctCap); err != nil {
		t.Fatalf("acct: got %v, want the acct pack's own answer (GW1)", err)
	}
	if _, _, err := r.RateOf("ten_bb", routeAcctCap); !errors.Is(err, errPackRouteUnknown) {
		t.Fatalf("an unbound tenant: got %v, want errPackRouteUnknown", err)
	}
}
