package controller_test

// RES-04 (REQ-RES-004, US-13; INV-03, INV-07, INV-16, INV-20; SoT 35.5): an observed compensation ends further action on the money question. At E7 a grant whose target is compensated is void
// as STATE_CHANGED and reaches nothing, whatever the pack allows (A1965). A target whose state cannot be established voids the grant as REVALIDATION_UNAVAILABLE, and the answer is never "not
// compensated"; only a capability the pack lists goes on then, for the inner Revalidator to decide. All data is SYNTHETIC; the faults are the simulation's.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

type compensationFake struct {
	compensated    bool
	err            error
	calls          int
	tenant, target string
}

func (r *compensationFake) Compensated(_ context.Context, tenantID, targetRef string) (bool, error) {
	r.calls++
	r.tenant, r.target = tenantID, targetRef
	return r.compensated, r.err
}

// precedenceRun runs one grant through the real controller with Precedence over the simulation's revalidator and returns the world's snapshot.
func precedenceRun(t *testing.T, rev *compensationFake, allowed []string, edit func(*World)) (Snapshot, controller.Outcome, error, string) {
	t.Helper()
	w, c, g := setup(t)
	if edit != nil {
		edit(w)
	}
	c.Reval = controller.Precedence{Inner: w, Compensations: rev, AllowedFrozen: allowed, AllowedInDoubt: allowed}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	return w.Snapshot(), out, err, g.Grant.GrantID
}

func TestACompensatedTargetVoidsTheGrantAsStateChangedAndReachesNothing(t *testing.T) {
	rev := &compensationFake{compensated: true}
	s, _, err, id := precedenceRun(t, rev, nil, nil)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	if s.Voids[id] != controller.VoidStateChanged {
		t.Fatalf("the grant is void as %q, want %q", s.Voids[id], controller.VoidStateChanged)
	}
	if len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(s.Receipts) != 0 {
		t.Fatalf("%d dispatches, %d spent, %d receipts after a compensation; want none", len(s.Dispatches), len(s.Spent), len(s.Receipts))
	}
	if rev.calls != 1 || rev.tenant != TenantID || rev.target != TargetRef {
		t.Errorf("the compensation was read %d times for %q/%q; want once for %q/%q", rev.calls, rev.tenant, rev.target, TenantID, TargetRef)
	}
}

func TestATargetThatIsNotCompensatedRunsAsBefore(t *testing.T) {
	s, _, err, id := precedenceRun(t, &compensationFake{}, nil, nil)
	if err != nil || s.Voids[id] != "" || len(s.Dispatches) != 1 || len(s.Receipts) != 1 {
		t.Fatalf("err %v, void %q, %d dispatches, %d receipts; want one clean write", err, s.Voids[id], len(s.Dispatches), len(s.Receipts))
	}
}

// One source shows the compensation and another fails: it is shown, so the write is void as a changed fact and not as a check that could not be made, for a listed capability too.
func TestACompensationThatOneSourceShowsStopsTheWriteWhenAnotherFails(t *testing.T) {
	for _, allowed := range [][]string{nil, {Capability}} {
		s, _, _, id := precedenceRun(t, &compensationFake{compensated: true, err: errors.New("synthetic: the other source is unreachable")}, allowed, nil)
		if s.Voids[id] != controller.VoidStateChanged || len(s.Dispatches) != 0 {
			t.Errorf("listed %v: void %q, %d dispatches; want STATE_CHANGED and nothing reached", allowed, s.Voids[id], len(s.Dispatches))
		}
	}
}

// A1965: after a confirmed compensation no further write is made, the listed ones included.
func TestACapabilityThePackListsIsStoppedByACompensationToo(t *testing.T) {
	s, _, _, id := precedenceRun(t, &compensationFake{compensated: true}, []string{Capability}, nil)
	if s.Voids[id] != controller.VoidStateChanged || len(s.Dispatches) != 0 || len(s.Spent) != 0 {
		t.Fatalf("void %q, %d dispatches, %d spent; want STATE_CHANGED and nothing reached", s.Voids[id], len(s.Dispatches), len(s.Spent))
	}
}

// A1965: while the state of the target is in doubt a listed capability goes on, and the inner Revalidator still decides it.
func TestACapabilityThePackListsGoesOnWhileTheStateIsInDoubt(t *testing.T) {
	doubt := func() *compensationFake {
		return &compensationFake{err: errors.New("synthetic: the state is not settled")}
	}
	s, _, err, id := precedenceRun(t, doubt(), []string{Capability}, nil)
	if err != nil || s.Voids[id] != "" || len(s.Dispatches) != 1 {
		t.Fatalf("err %v, void %q, %d dispatches; want the listed capability to run", err, s.Voids[id], len(s.Dispatches))
	}
	s, _, _, id = precedenceRun(t, doubt(), []string{Capability}, func(w *World) { w.RevalChanged = []string{"ownership"} })
	if s.Voids[id] != controller.VoidStateChanged || len(s.Dispatches) != 0 {
		t.Fatalf("void %q, %d dispatches; want the inner's STATE_CHANGED", s.Voids[id], len(s.Dispatches))
	}
	if s, _, _, id = precedenceRun(t, doubt(), []string{"sim.cap.other"}, nil); s.Voids[id] != controller.VoidRevalidationFailed || len(s.Dispatches) != 0 {
		t.Fatalf("another capability: void %q, %d dispatches; want REVALIDATION_UNAVAILABLE and none", s.Voids[id], len(s.Dispatches))
	}
}

func TestAnotherCapabilityIsNotLetThroughByTheAllowList(t *testing.T) {
	s, _, _, id := precedenceRun(t, &compensationFake{compensated: true}, []string{"sim.cap.other"}, nil)
	if s.Voids[id] != controller.VoidStateChanged || len(s.Dispatches) != 0 {
		t.Fatalf("void %q, %d dispatches; want STATE_CHANGED and none", s.Voids[id], len(s.Dispatches))
	}
}

func TestACompensationThatCannotBeReadVoidsTheGrantAndNeverReadsAsNotCompensated(t *testing.T) {
	s, _, _, id := precedenceRun(t, &compensationFake{err: errors.New("synthetic: the source is unreachable")}, nil, nil)
	if s.Voids[id] != controller.VoidRevalidationFailed || len(s.Dispatches) != 0 || len(s.Spent) != 0 {
		t.Fatalf("void %q, %d dispatches, %d spent; want REVALIDATION_UNAVAILABLE and nothing reached", s.Voids[id], len(s.Dispatches), len(s.Spent))
	}
}

func TestAPrecedenceWithNoInnerOrNoReaderVoidsTheGrant(t *testing.T) {
	for name, p := range map[string]controller.Precedence{"no reader": {}, "no inner": {Compensations: &compensationFake{}}} {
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

func TestTheInnerRevalidatorStillCountsWhenNothingIsCompensated(t *testing.T) {
	s, _, _, id := precedenceRun(t, &compensationFake{}, nil, func(w *World) { w.RevalChanged = []string{"ownership"} })
	if s.Voids[id] != controller.VoidStateChanged || len(s.Dispatches) != 0 {
		t.Fatalf("void %q, %d dispatches; want the inner's STATE_CHANGED", s.Voids[id], len(s.Dispatches))
	}
}

func TestAnObservedCompensationIsNamedAsTheChangedFact(t *testing.T) {
	w, _, g := setup(t)
	p := controller.Precedence{Inner: w, Compensations: &compensationFake{compensated: true}}
	got, err := p.Revalidate(ctx(t), g.Grant, controller.PlanStep{CapabilityID: Capability})
	if err != nil || got.Passed || len(got.ChangedFacts) != 1 || got.ChangedFacts[0] != controller.FactCompensation {
		t.Fatalf("got %+v, %v; want not passed with %q", got, err, controller.FactCompensation)
	}
}

// INV-20, A2119: the two doubts have a list each. A frozen target takes only what the pack lists for a frozen target, and that list opens nothing on a target whose state is merely not known.
func TestAFrozenTargetAndAnUnknownStateHaveAListEach(t *testing.T) {
	frozen := errors.Join(errors.New("synthetic: another source is unreachable"), controller.ErrTargetFrozen)
	unknown := errors.New("synthetic: the state is not known")
	for name, tc := range map[string]struct {
		err                 error
		onFrozen, onUnknown []string
		sent                bool
	}{
		"frozen, allowed only in doubt":      {frozen, nil, []string{Capability}, false},
		"frozen, allowed on a frozen target": {frozen, []string{Capability}, nil, true},
		"unknown, allowed only on a freeze":  {unknown, []string{Capability}, nil, false},
		"unknown, allowed in doubt":          {unknown, nil, []string{Capability}, true},
	} {
		w, c, g := setup(t)
		c.Reval = controller.Precedence{Inner: w, Compensations: &compensationFake{err: tc.err}, AllowedFrozen: tc.onFrozen, AllowedInDoubt: tc.onUnknown}
		_, _ = c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		s := w.Snapshot()
		if sent := len(s.Dispatches) == 1; sent != tc.sent || (!tc.sent && s.Voids[g.Grant.GrantID] != controller.VoidRevalidationFailed) {
			t.Errorf("%s: %d dispatches, void %q; want sent %v", name, len(s.Dispatches), s.Voids[g.Grant.GrantID], tc.sent)
		}
	}
}

// INV-03, INV-17, A1965 (EL on noema#1665): a target that nothing reads is not a state in doubt. The check was never made, so it stops every write, the listed ones included.
func TestATargetThatNothingReadsStopsAListedCapabilityToo(t *testing.T) {
	rev := &compensationFake{err: errors.Join(errors.New("synthetic: no source"), controller.ErrNoTargetReader)}
	s, _, _, id := precedenceRun(t, rev, []string{Capability}, nil)
	if s.Voids[id] != controller.VoidRevalidationFailed || len(s.Dispatches) != 0 || len(s.Spent) != 0 {
		t.Fatalf("void %q, %d dispatches, %d spent; want %q and nothing reached", s.Voids[id], len(s.Dispatches), len(s.Spent), controller.VoidRevalidationFailed)
	}
}
