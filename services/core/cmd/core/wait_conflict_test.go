package main

// OUT-04: a repeated evaluation whose decision can never be kept (REQ-STM-001, REQ-RES-005, INV-21, INV-30, AGENT-16). The runner, Trust and Trust's writer are the real ones, over PostgreSQL. SYNTHETIC.

import (
	"context"
	"testing"
	"time"
)

// outOfScope refuses every intent before any evidence is judged, and does what the test says each time it is asked.
type outOfScope struct{ asked func() }

func (o outOfScope) InScope(context.Context, string, string) (bool, error) {
	o.asked()
	return false, nil
}

// refusedOnce is a process that stopped between Trust's refusal, which the Record keeps, and the move that follows it.
func refusedOnce(t *testing.T) *wtWorld {
	t.Helper()
	w := &wtWorld{resWorld: newResWorld(t), failed: &fupFailures{}} // the intent as it was admitted: Trust verifies it
	w.cont = w.process()
	w.waitsUntil(w.clk.Now().Add(-time.Minute))
	w.cont.runner = w.resWorld.runner
	mend := func() {}
	w.svc.Ports.Scope = outOfScope{func() { mend = w.breaks(clzTenant, noRecord) }}
	if a, err := w.lapses.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || !a.Applied {
		t.Fatal(a, err)
	}
	w.cont.wg.Wait()
	mend()
	w.svc.Ports.Scope = outOfScope{func() {}}
	if w.state() != "EVALUATING" || w.count("DECISION_MADE") != 1 || w.failed.all() == "" {
		t.Fatalf("state %s, events %v, failed %q: the first evaluation must record its decision and stop before the move", w.state(), w.events(), w.failed.all())
	}
	return w
}

func (w *wtWorld) round() {
	w.t.Helper()
	w.clk.Advance(w.cont.run + time.Second)
	w.cont.pass(clzCtx(w.t))
	w.cont.wg.Wait()
}

// The same refusal again is the recorded one, and the investigation ends as it says.
func TestOUT04ARepeatedEvaluationTakesTheDecisionTheRecordHolds(t *testing.T) {
	w := refusedOnce(t)
	w.round()
	if w.state() != "REJECTED" || w.count("DECISION_MADE") != 1 {
		t.Errorf("state %s, events %v", w.state(), w.events())
	}
}

// Another pack was loaded meanwhile: Trust's answer does not agree with the one the Record holds for this evaluation, and no repeat of it ever will. The investigation goes to a person at once.
func TestOUT04AnEvaluationThatContradictsItsRecordedDecisionGoesToAPersonAtOnce(t *testing.T) {
	w := refusedOnce(t)
	w.svc.PackVersion = "synthetic.pack@1.0.1"
	w.round()
	if w.state() != "ESCALATED" {
		t.Errorf("state %s, events %v; want a handoff", w.state(), w.events())
	}
	at := len(w.events())
	w.round()
	if len(w.events()) != at || w.count("DECISION_MADE") != 1 || wtHas(w.events(), "GRANT") {
		t.Errorf("events %v: nothing is evaluated after the handoff", w.events())
	}
}
