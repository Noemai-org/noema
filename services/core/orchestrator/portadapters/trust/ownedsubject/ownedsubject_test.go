package ownedsubject_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ownedsubject"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// REQ-TRU-002, REQ-TRU-003; INV-11, INV-12, INV-19: T8 for a node whose target is one subject the principal holds, asked of the enterprise's own list of what the principal holds. SYNTHETIC.

type holder struct {
	refs  []string
	err   error
	asked []string
}

func (h *holder) Owned(_ context.Context, tenant contracts.CommonV1TenantId, kind, principal string) ([]string, error) {
	h.asked = append(h.asked, string(tenant)+"|"+kind+"|"+principal)
	return h.refs, h.err
}

const (
	tenant    = "ten_alpha"
	principal = "usr_bravo"
)

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func intent(target string) intake.AdmittedIntent {
	return intake.AdmittedIntent{TenantID: tenant, PrincipalID: principal, IntentID: "int_1", Version: 1, IntentNode: "v.node", CorrelationID: "corr_one", TargetRef: target}
}

func build(t *testing.T, h *holder) ownedsubject.Ownership {
	o, err := ownedsubject.New(ownedsubject.Config{TenantID: tenant, Holder: h, Nodes: map[string]ownedsubject.Node{"v.node": {ResourceKind: "v.thing"}}})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestTheTargetThePrincipalHoldsIsOwnedAndTheHolderIsAskedAsTheSession(t *testing.T) {
	h := &holder{refs: []string{"v.thing:A1", "v.thing:A2"}}
	owned, err := build(t, h).OwnsTarget(ctx(t), tenant, principal, intent("v.thing:A2"))
	if err != nil || !owned {
		t.Fatalf("owned %v err %v", owned, err)
	}
	if len(h.asked) != 1 || h.asked[0] != tenant+"|v.thing|"+principal {
		t.Fatalf("asked %v", h.asked)
	}
}

func TestATargetTheListLacksOrOfAnotherKindOrNoneIsNotOwnedAndNeedsNoReadWhenItIsNotAReference(t *testing.T) { // REQ-TRU-003
	h := &holder{refs: []string{"v.thing:A1"}}
	o := build(t, h)
	for _, target := range []string{"v.thing:B9", "", "v.other:A1", "v.thing:../A1"} {
		if owned, err := o.OwnsTarget(ctx(t), tenant, principal, intent(target)); err != nil || owned {
			t.Fatalf("%q: owned %v err %v", target, owned, err)
		}
	}
	if len(h.asked) != 1 {
		t.Fatalf("a target that is not a reference of the kind was asked about: %v", h.asked)
	}
}

func TestAReadThatFailsIsAnErrorNeverNotOwned(t *testing.T) { // INV-19
	h := &holder{err: errors.New("down: secret detail")}
	owned, err := build(t, h).OwnsTarget(ctx(t), tenant, principal, intent("v.thing:A1"))
	if err == nil || owned || !errors.Is(err, ownedsubject.ErrRead) || err.Error() != ownedsubject.ErrRead.Error() {
		t.Fatalf("owned %v err %v", owned, err)
	}
}

func TestAnotherTenantAnotherPrincipalNoDeadlineAndANodeWithoutOwnershipAreAnsweredBeforeAnyRead(t *testing.T) { // INV-11, INV-12
	h := &holder{refs: []string{"v.thing:A1"}}
	o := build(t, h)
	if _, err := o.OwnsTarget(ctx(t), "ten_other", principal, intent("v.thing:A1")); !errors.Is(err, ownedsubject.ErrTenant) {
		t.Fatalf("another tenant: %v", err)
	}
	other := intent("v.thing:A1")
	other.PrincipalID = "usr_charlie"
	if _, err := o.OwnsTarget(ctx(t), tenant, principal, other); !errors.Is(err, ownedsubject.ErrIntent) {
		t.Fatalf("another principal's intent: %v", err)
	}
	if _, err := o.OwnsTarget(context.Background(), tenant, principal, intent("v.thing:A1")); !errors.Is(err, ownedsubject.ErrNoDeadline) {
		t.Fatalf("no deadline: %v", err)
	}
	free := intent("v.thing:A1")
	free.IntentNode = "v.free"
	if owned, err := o.OwnsTarget(ctx(t), tenant, principal, free); err != nil || !owned {
		t.Fatalf("a node with no ownership slot: %v %v", owned, err)
	}
	if len(h.asked) != 0 {
		t.Fatalf("asked %v", h.asked)
	}
}

func TestTheZeroValueAndAnUnusableConfigRefuse(t *testing.T) {
	if _, err := (ownedsubject.Ownership{}).OwnsTarget(ctx(t), tenant, principal, intent("v.thing:A1")); !errors.Is(err, ownedsubject.ErrConfig) {
		t.Fatalf("zero value: %v", err)
	}
	for _, c := range []ownedsubject.Config{{}, {TenantID: tenant, Holder: &holder{}}, {TenantID: tenant, Holder: &holder{}, Nodes: map[string]ownedsubject.Node{"n": {ResourceKind: "bad"}}}} {
		if _, err := ownedsubject.New(c); !errors.Is(err, ownedsubject.ErrConfig) {
			t.Fatalf("%+v: %v", c, err)
		}
	}
}
