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

// Another pack was loaded meanwhile: Trust's answer does not agree with the one the Record holds for this evaluation, and no repeat of it ever will. The investigation rests where every
// UNKNOWN does, the operator is told once, and nothing on the Record says that a person has it (A1850, A1964).
func TestOUT04AnEvaluationThatContradictsItsRecordedDecisionRestsAndTheOperatorIsToldOnce(t *testing.T) {
	w := refusedOnce(t)
	w.svc.PackVersion = "synthetic.pack@1.0.1"
	w.round()
	at := len(w.events())
	w.round()
	w.round()
	if w.state() != "BLOCKED_UNKNOWN" || w.count("OPS_ALERT_RAISED") != 1 || len(w.events()) != at {
		t.Errorf("state %s, events %v; want it at rest with one alert", w.state(), w.events())
	}
	var escalated int
	if err := w.admin.QueryRow(clzCtx(t), `SELECT count(*) FROM record_event WHERE payload->>'to' LIKE 'ESCALAT%'`).Scan(&escalated); err != nil || escalated != 0 {
		t.Errorf("%d moves to a handoff, %v: nobody has it", escalated, err)
	}
	if w.count("DECISION_MADE") != 1 || wtHas(w.events(), "GRANT") {
		t.Errorf("events %v", w.events())
	}
}
