package store_test

// A1167 (replaces A1155's wording; A985, A1146, A1170), REQ-VER-006, REQ-VER-008, REQ-AUD-001; INV-03, INV-37, EC-E16: the finding writer calls effect_slot_settle, in the transaction that stores the
// finding, only for an EFFECT_CONFIRMED finding of a slot the caller read as UNKNOWN. An EFFECT_ABSENT_CONFIRMED finding is stored and settles nothing (the slot keeps its state, and its Record
// event survives). Nothing else ever asks for a settle, because 0059 would roll the finding and its event back. SYNTHETIC data only (AGENT-25).

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func (r *findingRig) found() {
	r.rd.answer = func() effectfinding.Answer {
		return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: fCommand, EffectRef: "eff_synth1", AppliedAt: clock.System{}.Now().UTC()}}
	}
}

func (r *findingRig) settleFinding(t *testing.T) string {
	t.Helper()
	var s *string
	if err := r.admin.QueryRow(ctx(t), `SELECT settle_finding_id FROM effect_slot WHERE tenant_id = $1 AND slot_key = $2 AND slot_epoch = 1`, tenant, fSlot).Scan(&s); err != nil {
		t.Fatal(err)
	}
	if s == nil {
		return ""
	}
	return *s
}

// An EFFECT_CONFIRMED finding of an UNKNOWN slot moves it to APPLIED in the same transaction, naming the finding; the event is on the Record and the chain verifies.
func TestAConfirmedFindingOfAnUnknownSlotSettlesItToAppliedInTheSameTransaction(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	r.found()
	req := r.request()
	req.SlotWasUnknown = true
	if _, err := r.run(t, req); err != nil {
		t.Fatal(err)
	}
	if st := r.slotState(t); st != "APPLIED" {
		t.Fatalf("slot %s, want APPLIED: an EFFECT_CONFIRMED finding settles an UNKNOWN slot (A985, A1167)", st)
	}
	if id := r.settleFinding(t); id != fRead {
		t.Fatalf("settle_finding_id %q, want %q", id, fRead)
	}
	if evs := r.events(t); len(evs) != 1 || evs[0].Payload["finding_answer"] != "FOUND" {
		t.Fatalf("events %+v, want one FOUND finding", evs)
	}
	r.mustVerifyChain(t)
}

// An EFFECT_ABSENT_CONFIRMED finding is stored and settles nothing: the slot stays UNKNOWN (the safe side: no new attempt can start), and its Record event survives.
func TestAnAbsentFindingIsStoredAndSettlesNothingEvenForAnUnknownSlot(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	req := r.request()
	req.SlotWasUnknown = true
	if _, err := r.run(t, req); err != nil {
		t.Fatal(err)
	}
	if st := r.slotState(t); st != "UNKNOWN" || r.settleFinding(t) != "" {
		t.Fatalf("slot %s, settle %q: an absent finding settles nothing", st, r.settleFinding(t))
	}
	if fs := r.slotFindings(t); len(fs) != 1 || fs[0].State != "EFFECT_ABSENT_CONFIRMED" {
		t.Fatalf("slot findings %+v, want one EFFECT_ABSENT_CONFIRMED", fs)
	}
	if evs := r.events(t); len(evs) != 1 {
		t.Fatalf("%d events, want the finding's event on the Record", len(evs))
	}
	r.mustVerifyChain(t)
}

// A confirmed finding of a slot that is not UNKNOWN (DISPATCHED: only Execution moves it, A1146) is stored and asks for no settle.
func TestAConfirmedFindingOfADispatchedSlotAsksForNoSettle(t *testing.T) {
	r := newFindingRig(t, "DISPATCHED", 0)
	r.found()
	if _, err := r.run(t, r.request()); err != nil {
		t.Fatal(err)
	}
	if st := r.slotState(t); st != "DISPATCHED" || r.settleFinding(t) != "" {
		t.Fatalf("slot %s, settle %q: nothing settles a DISPATCHED slot here", st, r.settleFinding(t))
	}
	if evs := r.events(t); len(evs) != 1 {
		t.Fatalf("%d events, want one", len(evs))
	}
}

// A caller that says UNKNOWN about a slot that is not fails closed: the settle is refused by the database and the finding and its event are rolled back with it (EC-E16).
func TestAClaimThatASlotIsUnknownWhenItIsNotRollsTheWholeFindingBack(t *testing.T) {
	r := newFindingRig(t, "DISPATCHED", 0)
	r.found()
	req := r.request()
	req.SlotWasUnknown = true
	if res, err := r.run(t, req); err == nil {
		t.Fatalf("a settle of a DISPATCHED slot returned %+v", res)
	}
	if n := len(r.events(t)); n != 0 || len(r.slotFindings(t)) != 0 || r.slotState(t) != "DISPATCHED" {
		t.Fatalf("%d events, %d slot findings, slot %s: something of the refused settle stayed", n, len(r.slotFindings(t)), r.slotState(t))
	}
}

// Only a confirmed finding asks for a settle: a NOT_YET_KNOWN read, whatever the caller says about the slot, stores its event and moves nothing.
func TestANotYetKnownReadAsksForNoSettle(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	r.rd.answer = func() effectfinding.Answer { return effectfinding.Answer{Kind: effectverify.NotYetKnown} }
	req := r.request()
	req.SlotWasUnknown = true
	if _, err := r.run(t, req); err != nil {
		t.Fatal(err)
	}
	if st := r.slotState(t); st != "UNKNOWN" || r.settleFinding(t) != "" || len(r.slotFindings(t)) != 0 {
		t.Fatalf("slot %s: a NOT_YET_KNOWN read moved something", st)
	}
}
