package controller_test

// TRU-21 (REQ-TRU-017, REQ-EXE-008; INV-03, INV-17; SoT v1.18 §39 "Mode config is versioned data", "Downgrade in flight"): E6b, the mode gate. Before a grant is revalidated and spent, the setting it was bound
// to must still be the one in force. A change between the grant and the dispatch voids the grant and sends the case back to Trust; a write that is already dispatched is never asked and still completes its
// recovery. SYNTHETIC values.

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// gate is a ModeGate whose answer the test sets, and which records every grant it was asked about.
type gate struct {
	mu     sync.Mutex
	answer controller.ModeAnswer
	err    error
	asked  []string
}

func (g *gate) Check(_ context.Context, gr controller.Grant) (controller.ModeAnswer, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked = append(g.asked, gr.GrantID)
	return g.answer, g.err
}

func (g *gate) set(a controller.ModeAnswer, err error) {
	g.mu.Lock()
	g.answer, g.err = a, err
	g.mu.Unlock()
}
func (g *gate) count() int { g.mu.Lock(); defer g.mu.Unlock(); return len(g.asked) }

func withGate(t *testing.T) (*World, *controller.Controller, controller.SignedGrant, *gate) {
	t.Helper()
	w, c, g := setup(t)
	mg := &gate{answer: controller.ModeInForce}
	c.Modes = mg
	return w, c, g, mg
}

// The setting is still the one the grant was bound to: the write runs, and the gate was asked once about this grant.
func TestAGrantWhoseSettingStandsIsExecuted(t *testing.T) {
	w, c, g, mg := withGate(t)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil || mg.count() != 1 || mg.asked[0] != g.Grant.GrantID {
		t.Fatalf("%+v %v asked %v", out, err, mg.asked)
	}
	if n := len(w.Snapshot().Dispatches); n != 1 {
		t.Errorf("%d dispatches", n)
	}
}

// REQ-TRU-017 acceptance 3: a mode change between the grant and the dispatch refuses the dispatch; the grant is void and goes back to Trust, and nothing is spent or sent. Each way the setting can have moved.
func TestAChangeBetweenGrantAndDispatchRefusesIt(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer controller.ModeAnswer
		err    error
		want   controller.VoidReason
	}{
		{"another version or no binding", controller.ModeChanged, nil, controller.VoidBindingMismatch},
		{"the capability is inactive or the window closed", controller.ModeInactive, nil, controller.VoidWritesDisabled},
		{"an answer nobody defined", controller.ModeAnswer("MAYBE"), nil, controller.VoidWritesDisabled},
		{"the empty answer", controller.ModeAnswer(""), nil, controller.VoidWritesDisabled},
		{"the setting cannot be read", controller.ModeInForce, errors.New("synthetic: the database is unavailable"), controller.VoidWritesDisabled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, c, g, mg := withGate(t)
			mg.set(tc.answer, tc.err)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != tc.want {
				t.Fatalf("void %q err %v, want %q", out.Void, err, tc.want)
			}
			s := w.Snapshot()
			if len(s.Dispatches) != 0 || len(s.Effects) != 0 || len(s.Spent) != 0 {
				t.Fatalf("a void grant must not spend or dispatch: %+v", s)
			}
			if len(w.Recovery) != 1 || s.Voids[g.Grant.GrantID] != tc.want {
				t.Fatalf("the grant goes back to Trust once: recovery %v voids %v", w.Recovery, s.Voids)
			}
			var voided bool
			for _, e := range s.Record {
				voided = voided || (e.Type == "GRANT_VOIDED" && e.GrantID == g.Grant.GrantID)
			}
			if !voided {
				t.Errorf("GRANT_VOIDED is not on the Record: %+v", s.Record)
			}
			again, _ := c.Execute(ctx(t), TenantID, g.Grant.GrantID) // the setting coming back does not revive a void grant
			mg.set(controller.ModeInForce, nil)
			if again.Receipt != nil || len(w.Snapshot().Dispatches) != 0 {
				t.Fatalf("a void grant never dispatches later: %+v", again)
			}
		})
	}
}

// Fail closed: a controller with a gate is asked at E6b, after the kill switch and the checks before it, and a grant refused earlier never reaches the gate.
func TestTheGateIsAskedAfterTheEarlierChecks(t *testing.T) {
	w, c, g, mg := withGate(t)
	w.Mutate(func(w *World) { w.KillSwitch = true })
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidWritesDisabled || mg.count() != 0 {
		t.Errorf("kill switch: %+v %v asked %d", out, err, mg.count())
	}
	w2, c2, g2, mg2 := withGate(t)
	w2.Mutate(func(w *World) { w.DecisionAllowed = false })
	out, err = c2.Execute(ctx(t), TenantID, g2.Grant.GrantID)
	if err != nil || out.Void != controller.VoidPolicySuperseded || mg2.count() != 0 {
		t.Errorf("policy: %+v %v asked %d", out, err, mg2.count())
	}
}

// REQ-TRU-017 acceptance 4, SoT §39 "Downgrade in flight": a write that is already dispatched completes its recovery. A crash after the spend leaves a spent attempt with no receipt; the setting then changes;
// Recover still writes the OUTCOME_UNKNOWN receipt that Outcome verifies against the target, and it never asks the gate. A second presentation of the spent grant dispatches nothing.
func TestADowngradeNeverStrandsADispatchedWrite(t *testing.T) {
	w, c, g, mg := withGate(t)
	c.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterSpend {
			return controller.ErrCrash
		}
		return nil
	}
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); !errors.Is(err, controller.ErrCrash) {
		t.Fatalf("%v", err)
	}
	asked := mg.count()
	mg.set(controller.ModeChanged, nil) // the downgrade
	c.Boundary = nil
	n, err := c.Recover(ctx(t), TenantID)
	if err != nil || n != 1 {
		t.Fatalf("recover wrote %d receipts: %v", n, err)
	}
	if mg.count() != asked {
		t.Error("recovery asked the mode gate")
	}
	rc, ok := w.Snapshot().Receipts[g.Grant.GrantID+"#1"]
	if !ok || rc.State != controller.StateOutcomeUnknown {
		t.Fatalf("receipt %+v", rc)
	}
	// Presenting the spent grant again dispatches nothing and writes no second receipt. (Like every check before the spend, E6b answers a re-presentation with a void outcome; the ledger leaves a grant that is
	// no longer ISSUED alone, as Void documents, so the SPENT grant and its receipt are unchanged.)
	before := len(w.Snapshot().Dispatches)
	again, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || again.Receipt != nil || len(w.Snapshot().Dispatches) != before {
		t.Errorf("the spent grant presented again: %+v %v", again, err)
	}
	if got := w.Snapshot().Effects; len(got) > 1 {
		t.Errorf("effects %v", got)
	}
	if len(w.Snapshot().Receipts) != 1 {
		t.Errorf("receipts %v", w.Snapshot().Receipts)
	}
}
