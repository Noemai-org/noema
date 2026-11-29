package controller_test

// RES-04 (REQ-RES-004, US-13; INV-03, INV-07, INV-16, INV-20; SoT 35.5): an observed reversal ends further action on the money question. At E7 a grant whose target is reversed is void
// as STATE_CHANGED and reaches nothing, except a capability the pack allows after a reversal (escalation or evidence actions required by policy). A reversal that cannot be read voids
// the grant as REVALIDATION_UNAVAILABLE: the answer is never "not reversed". All data is SYNTHETIC; the faults are the simulation's.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

type reversalFake struct {
	reversed       bool
	err            error
	calls          int
	tenant, target string
}

func (r *reversalFake) Reversed(_ context.Context, tenantID, targetRef string) (bool, error) {
	r.calls++
	r.tenant, r.target = tenantID, targetRef
	return r.reversed, r.err
}

// precedenceRun runs one grant through the real controller with Precedence over the simulation's revalidator and returns the world's snapshot.
func precedenceRun(t *testing.T, rev *reversalFake, allowed []string, edit func(*World)) (Snapshot, controller.Outcome, error, string) {
	t.Helper()
	w, c, g := setup(t)
	if edit != nil {
		edit(w)
	}
	c.Reval = controller.Precedence{Inner: w, Reversals: rev, AllowedAfterReversal: allowed}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	return w.Snapshot(), out, err, g.Grant.GrantID
}

func TestAReversedTargetVoidsTheGrantAsStateChangedAndReachesNothing(t *testing.T) {
	rev := &reversalFake{reversed: true}
	s, _, err, id := precedenceRun(t, rev, nil, nil)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	if s.Voids[id] != controller.VoidStateChanged {
		t.Fatalf("the grant is void as %q, want %q", s.Voids[id], controller.VoidStateChanged)
	}
	if len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(s.Receipts) != 0 {
		t.Fatalf("%d dispatches, %d spent, %d receipts after a reversal; want none", len(s.Dispatches), len(s.Spent), len(s.Receipts))
	}
	if rev.calls != 1 || rev.tenant != TenantID || rev.target != TargetRef {
		t.Errorf("the reversal was read %d times for %q/%q; want once for %q/%q", rev.calls, rev.tenant, rev.target, TenantID, TargetRef)
	}
}

func TestATargetThatIsNotReversedRunsAsBefore(t *testing.T) {
	s, _, err, id := precedenceRun(t, &reversalFake{}, nil, nil)
	if err != nil || s.Voids[id] != "" || len(s.Dispatches) != 1 || len(s.Receipts) != 1 {
		t.Fatalf("err %v, void %q, %d dispatches, %d receipts; want one clean write", err, s.Voids[id], len(s.Dispatches), len(s.Receipts))
	}
}

func TestACapabilityThePackAllowsAfterAReversalIsNotStopped(t *testing.T) {
	s, _, err, id := precedenceRun(t, &reversalFake{reversed: true}, []string{Capability}, nil)
	if err != nil || s.Voids[id] != "" || len(s.Dispatches) != 1 {
		t.Fatalf("err %v, void %q, %d dispatches; want the allowed capability to run", err, s.Voids[id], len(s.Dispatches))
	}
}

func TestAnotherCapabilityIsNotLetThroughByTheAllowList(t *testing.T) {
	s, _, _, id := precedenceRun(t, &reversalFake{reversed: true}, []string{"sim.cap.other"}, nil)
	if s.Voids[id] != controller.VoidStateChanged || len(s.Dispatches) != 0 {
		t.Fatalf("void %q, %d dispatches; want STATE_CHANGED and none", s.Voids[id], len(s.Dispatches))
	}
}

func TestAReversalThatCannotBeReadVoidsTheGrantAndNeverReadsAsNotReversed(t *testing.T) {
	s, _, _, id := precedenceRun(t, &reversalFake{err: errors.New("synthetic: the ledger is unreachable")}, nil, nil)
	if s.Voids[id] != controller.VoidRevalidationFailed || len(s.Dispatches) != 0 || len(s.Spent) != 0 {
		t.Fatalf("void %q, %d dispatches, %d spent; want REVALIDATION_UNAVAILABLE and nothing reached", s.Voids[id], len(s.Dispatches), len(s.Spent))
	}
}

func TestAPrecedenceWithNoInnerOrNoReaderVoidsTheGrant(t *testing.T) {
	for name, p := range map[string]controller.Precedence{"no reader": {}, "no inner": {Reversals: &reversalFake{}}} {
		w, c, g := setup(t)
		if name == "no reader" {
			p.Inner = w
		}
		c.Reval = p
		if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s := w.Snapshot(); s.Voids[g.Grant.GrantID] != controller.VoidRevalidationFailed || len(s.Dispatches) != 0 {
			t.Errorf("%s: void %q, %d dispatches; want REVALIDATION_UNAVAILABLE and none", name, s.Voids[g.Grant.GrantID], len(s.Dispatches))
		}
	}
}

func TestTheInnerRevalidatorStillCountsWhenNothingIsReversed(t *testing.T) {
	s, _, _, id := precedenceRun(t, &reversalFake{}, nil, func(w *World) { w.RevalChanged = []string{"ownership"} })
	if s.Voids[id] != controller.VoidStateChanged || len(s.Dispatches) != 0 {
		t.Fatalf("void %q, %d dispatches; want the inner's STATE_CHANGED", s.Voids[id], len(s.Dispatches))
	}
}

func TestAnObservedReversalIsNamedAsTheChangedFact(t *testing.T) {
	w, _, g := setup(t)
	p := controller.Precedence{Inner: w, Reversals: &reversalFake{reversed: true}}
	got, err := p.Revalidate(ctx(t), g.Grant, controller.PlanStep{CapabilityID: Capability})
	if err != nil || got.Passed || len(got.ChangedFacts) != 1 || got.ChangedFacts[0] != controller.FactReversal {
		t.Fatalf("got %+v, %v; want not passed with %q", got, err, controller.FactReversal)
	}
}
