package main

// RES-04 (REQ-RES-004; US-13; INV-03, INV-17, INV-19, INV-20): a compensation that lands between the grant and the dispatch of a governed write stops it. The stack is real (res04_world_test.go).

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// granted is a grant of the governed write on the rig's present subject, issued against the target's state as it is now.
func (w *r4World) granted(t *testing.T) string {
	t.Helper()
	g, _, err := w.rcvIssue(rcvCtx(t), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func (w *r4World) execute(t *testing.T, grantID string) controller.Outcome {
	t.Helper()
	out, err := w.ctl.Execute(rcvCtx(t), rcvTenant, grantID)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	return out
}

// mustBeVoid checks a write that was stopped at E7: the reason, one GRANT_VOIDED on the Record, nothing spent for it and no write at the target since `sent`.
func (w *r4World) mustBeVoid(t *testing.T, grantID string, sent int, want controller.VoidReason, changedFact string) {
	t.Helper()
	const observed = `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'REVALIDATION_FAILED' AND payload->>'changed_fact' = $2`
	before := w.count(observed, rcvTenant, changedFact)
	out := w.execute(t, grantID)
	if n, _ := w.px.Writes(); n != sent {
		t.Fatalf("the target was sent %d writes; want %d: the write was dispatched (outcome %+v)", n, sent, out)
	}
	if out.Void != want || out.Receipt != nil {
		t.Fatalf("outcome %+v; want the grant void as %s", out, want)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_VOIDED' AND object_ref = $2 AND payload->>'reason' = $3`, rcvTenant, grantID, string(want)); n != 1 {
		t.Errorf("%d GRANT_VOIDED events with %s; want 1", n, want)
	}
	if n := w.count(`SELECT count(*) FROM grant_spend WHERE tenant_id = $1 AND grant_id = $2`, rcvTenant, grantID); n != 0 {
		t.Errorf("the grant was spent")
	}
	if changedFact != "" {
		if n := w.count(observed, rcvTenant, changedFact) - before; n != 1 {
			t.Errorf("%d REVALIDATION_FAILED events that name %s; want 1", n, changedFact)
		}
	}
}

// revalidationReads is how many evidence items this tenant's Record holds that were read for a revalidation.
func (w *r4World) revalidationReads() int {
	return w.count(`SELECT count(*) FROM evidence_item WHERE tenant_id = $1 AND read_by = 'EXECUTION_REVALIDATION'`, rcvTenant)
}

// US-13, REQ-RES-004: the compensation posts after the grant was issued and before the write is dispatched. The write is stopped, the Record says why, and the target receives no command.
func TestACompensationThatLandsAfterTheGrantVoidsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	grant, held := w.granted(t), w.tg.effects(t)

	w.src.compensate(t, "POSTED")

	w.mustBeVoid(t, grant, 0, controller.VoidStateChanged, controller.FactCompensation)
	if n := w.revalidationReads(); n != 4 {
		t.Errorf("%d evidence items read for the revalidation; want the target's four, read fresh", n)
	}
	if n := w.count(`SELECT count(*) FROM context_snapshot WHERE tenant_id = $1`, rcvTenant); n != 0 {
		t.Errorf("%d snapshots; the revalidation seals none", n)
	}
	// A second presentation of the void grant still sends nothing (AGENT-08).
	out := w.execute(t, grant)
	if n, _ := w.px.Writes(); out.Receipt != nil || n != 0 || w.tg.effects(t) != held {
		t.Errorf("the void grant was dispatched when presented again: %+v, %d writes", out, n)
	}
}

// REQ-RES-004: with no compensation the same write is dispatched, once.
func TestWithNoCompensationTheWriteIsDispatched(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	held := w.tg.effects(t)
	out := w.execute(t, w.granted(t))
	if n, _ := w.px.Writes(); out.Void != "" || out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged || n != 1 || w.tg.effects(t) != held+1 {
		t.Fatalf("outcome %+v, %d writes; want one dispatched write (Record %v)", out, n, w.events())
	}
	if n := w.revalidationReads(); n != 4 {
		t.Errorf("%d evidence items read for the revalidation; want 4", n)
	}
}

// INV-19: a source that cannot answer is never "no compensation". The grant is void and nothing is sent.
func TestAReadThatCannotBeMadeVoidsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	grant := w.granted(t)
	w.src.unavailable(t)
	w.mustBeVoid(t, grant, 0, controller.VoidRevalidationFailed, "")
}

// INV-11, INV-12, A1313: the fresh read of E7 is made as the grant's own person. A subject that person does not own is not readable to them, so a grant that names another person passes nothing.
func TestAGrantThatNamesAnotherPersonsSubjectVoidsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	w.grantAs = func(g *controller.Grant) { g.PrincipalID = "usr_other" }
	w.mustBeVoid(t, w.granted(t), 0, controller.VoidRevalidationFailed, "")
}

// INV-19: a compensation that is still pending can go either way, so the state is not known and the grant is void.
func TestACompensationStillPendingVoidsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	grant := w.granted(t)
	w.src.compensate(t, "PENDING")
	w.mustBeVoid(t, grant, 0, controller.VoidRevalidationFailed, "")
}

// INV-17, INV-19: a mapping that reads no compensation cannot show one. When the correction was made at the target itself, by another client of it, its version moved after the grant was issued, so the
// write is stopped as a changed state by its own revalidator, which names the pack's fact.
func TestWithAMappingThatReadsNoCompensationAMovedTargetStillStopsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, false)
	grant := w.granted(t)
	w.src.compensate(t, "POSTED")
	w.tg.arm(t, "fp-outside_writer-1", "outside_writer", w.subject, nil)
	w.mustBeVoid(t, grant, 0, controller.VoidStateChanged, "subject_resource.status")
}

// A2313 (OD-P-327, REQ-RES-004): a compensation that is not the whole amount in one entry is not observed as one, and the write is stopped all the same: the grant is void and nothing is sent.
func TestACompensationThatIsNotTheWholeAmountIsNotConfirmedAndStillStopsTheWrite(t *testing.T) {
	t.Parallel()
	for name, parts := range map[string]func(whole int64) []int64{
		"smaller":    func(whole int64) []int64 { return []int64{whole - 1} },
		"larger":     func(whole int64) []int64 { return []int64{whole + 1} },
		"two halves": func(whole int64) []int64 { return []int64{whole / 2, whole / 2} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newR4World(t, true)
			grant := w.granted(t)
			w.src.compensateInParts(t, parts)
			out := w.execute(t, grant)
			if n, _ := w.px.Writes(); out.Void == "" || out.Receipt != nil || n != 0 {
				t.Fatalf("outcome %+v, %d writes; want a void grant and nothing sent", out, n)
			}
			if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'REVALIDATION_FAILED' AND payload->>'changed_fact' = $2`, rcvTenant, controller.FactCompensation); n != 0 {
				t.Errorf("the Record says the compensation was observed (%d)", n)
			}
		})
	}
}
