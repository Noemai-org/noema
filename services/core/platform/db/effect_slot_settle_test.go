package db_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EXE-14 slice 3 (A985, A945, A921, A944; REQ-EXE-009; INV-31, INV-37, AGENT-08). SYNTHETIC data only.
//
// An UNKNOWN slot is never moved by its holder. Only an Outcome finding of the slot, typed by the effect state it reads, moves it: EFFECT_CONFIRMED takes it to APPLIED (`effect_slot_settle`, the Outcome
// login's alone); EFFECT_ABSENT_CONFIRMED, under the strict rule of A945, is the finding a release rests on (`effect_slot_release`, unchanged in who may call it). The table trigger allows no other way
// out of UNKNOWN. The Record events of these moves wait for the Record chain to move to record-event.v4 (A983).

// effectFinding records the Outcome finding of an effect state for a slot as the tenant's Outcome login, `as_of` now by the database's clock.
func (w *slotWorld) effectFinding(pool *pgxpool.Pool, t testing.TB, id, slot string, epoch int, state string) error {
	t.Helper()
	_, err := pool.Exec(ctx(t), `SELECT effect_slot_record_effect_finding($1, $2, $3, $4, now(), 'read_' || $1)`, id, slot, epoch, state)
	return err
}

func (w *slotWorld) settle(pool *pgxpool.Pool, t testing.TB, slot string, epoch int, finding string) error {
	t.Helper()
	_, err := pool.Exec(ctx(t), `SELECT effect_slot_settle($1, $2, $3)`, slot, epoch, finding)
	return err
}

func (w *slotWorld) mustEffectFinding(t testing.TB, id, slot string, epoch int, state string) {
	t.Helper()
	if err := w.effectFinding(w.outA, t, id, slot, epoch, state); err != nil {
		t.Fatalf("finding %s (%s): %v", id, state, err)
	}
}

// A985: a finding of EFFECT_CONFIRMED, written by Outcome, takes an UNKNOWN slot to APPLIED, and the slot carries the finding.
func TestEffectSlotAConfirmedFindingMovesAnUnknownSlotToApplied(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.mustEffectFinding(t, "fnd_c", "slot_1", 1, "EFFECT_CONFIRMED")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("a finding alone moves nothing: %s", st)
	}
	if err := w.settle(w.outA, t, "slot_1", 1, "fnd_c"); err != nil {
		t.Fatalf("Outcome settles on its own finding: %v", err)
	}
	if st := w.state(t, "slot_1", 1); st != "APPLIED" {
		t.Fatalf("the slot is APPLIED: %s", st)
	}
	var f string
	if err := w.admin.QueryRow(ctx(t), `SELECT settle_finding_id FROM effect_slot WHERE slot_key = 'slot_1' AND slot_epoch = 1`).Scan(&f); err != nil || f != "fnd_c" {
		t.Fatalf("the slot carries the finding that moved it: %q %v", f, err)
	}
}

// A985: the holder never moves an UNKNOWN slot, by the advance or by the settle; Execution has no way to write a finding or to settle.
func TestEffectSlotTheHolderNeverMovesAnUnknownSlot(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.mustEffectFinding(t, "fnd_c", "slot_1", 1, "EFFECT_CONFIRMED")
	for _, to := range []string{"APPLIED", "RELEASED", "DISPATCHED"} {
		wantCode(t, w.advance(w.execA, t, "slot_1", 1, to), "23", "the holder advances an UNKNOWN slot to "+to)
	}
	wantCode(t, w.settle(w.execA, t, "slot_1", 1, "fnd_c"), "42501", "Execution settles")
	wantCode(t, w.effectFinding(w.execA, t, "fnd_x", "slot_1", 1, "EFFECT_CONFIRMED"), "42501", "Execution writes a finding")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays UNKNOWN: %s", st)
	}
}

// A985: the table trigger matches. No update leaves UNKNOWN for APPLIED without the finding that moved it, even by the owner's own statement.
func TestEffectSlotTheTableLetsNoUpdateLeaveUnknownForAppliedWithoutAFinding(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	_, err := w.admin.Exec(ctx(t), `UPDATE effect_slot SET state = 'APPLIED' WHERE slot_key = 'slot_1' AND slot_epoch = 1`)
	wantCode(t, err, "23", "UNKNOWN to APPLIED with no finding")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays UNKNOWN: %s", st)
	}
	if _, err := w.reserve(t, w.execA, "slot_2", revCap, "lk_2", "grt_2", "dec_1"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"DISPATCHED", "APPLIED"} {
		if err := w.advance(w.execA, t, "slot_2", 1, to); err != nil {
			t.Fatal(err)
		}
	}
	_, err = w.admin.Exec(ctx(t), `UPDATE effect_slot SET settle_finding_id = 'fnd_x' WHERE slot_key = 'slot_2' AND slot_epoch = 1`)
	wantCode(t, err, "23", "a slot that did not leave UNKNOWN carries no settling finding")
}

// A985: a finding that does not read EFFECT_CONFIRMED settles nothing; an absence settles nothing either, it is what a release rests on.
func TestEffectSlotOnlyAConfirmedFindingOfThisSlotAndEpochSettles(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	slotInUnknown(t, w, "slot_2")
	w.mustEffectFinding(t, "fnd_a", "slot_1", 1, "EFFECT_ABSENT_CONFIRMED")
	wantCode(t, w.settle(w.outA, t, "slot_1", 1, "fnd_a"), "23", "an absence settles")
	w.mustEffectFinding(t, "fnd_c2", "slot_2", 1, "EFFECT_CONFIRMED")
	wantCode(t, w.settle(w.outA, t, "slot_1", 1, "fnd_c2"), "23", "the finding of another slot")
	wantCode(t, w.settle(w.outA, t, "slot_1", 2, "fnd_c2"), "23", "a slot of another epoch")
	wantCode(t, w.settle(w.outA, t, "slot_1", 1, "fnd_nope"), "23", "a finding that does not exist")
	wantCode(t, w.effectFinding(w.outA, t, "fnd_p", "slot_1", 1, "EFFECT_PENDING"), "23", "a finding of a state a slot does not read")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("slot_1 stays UNKNOWN: %s", st)
	}
}

// A985: a slot that is not UNKNOWN is not settled; a second finding on a slot that has moved is refused, and the first one stays.
func TestEffectSlotASettleIsOnlyForAnUnknownSlotAndOnlyOnce(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_r", revCap, "lk_r", "grt_r", "dec_1"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.effectFinding(w.outA, t, "fnd_r", "slot_r", 1, "EFFECT_CONFIRMED"), "23", "a RESERVED slot was never sent: no finding")
	if err := w.advance(w.execA, t, "slot_r", 1, "DISPATCHED"); err != nil {
		t.Fatal(err)
	}
	w.mustEffectFinding(t, "fnd_d", "slot_r", 1, "EFFECT_CONFIRMED")
	wantCode(t, w.settle(w.outA, t, "slot_r", 1, "fnd_d"), "23", "a DISPATCHED slot is moved by its holder or by a verdict, not by a settle")

	slotInUnknown(t, w, "slot_1")
	w.mustEffectFinding(t, "fnd_c", "slot_1", 1, "EFFECT_CONFIRMED")
	if err := w.settle(w.outA, t, "slot_1", 1, "fnd_c"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.settle(w.outA, t, "slot_1", 1, "fnd_c"), "23", "a second settle on the same finding")
	wantCode(t, w.effectFinding(w.outA, t, "fnd_c2", "slot_1", 1, "EFFECT_CONFIRMED"), "23", "a second finding on an APPLIED slot")
	var f string
	if err := w.admin.QueryRow(ctx(t), `SELECT settle_finding_id FROM effect_slot WHERE slot_key = 'slot_1' AND slot_epoch = 1`).Scan(&f); err != nil || f != "fnd_c" {
		t.Fatalf("the first finding stays: %q %v", f, err)
	}
}

// A985, A921: a finding from before the slot's last transition cannot move it: the slot went UNKNOWN after the finding was read.
func TestEffectSlotAFindingFromBeforeTheSlotWentUnknownSettlesNothing(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	if err := w.advance(w.execA, t, "slot_1", 1, "DISPATCHED"); err != nil {
		t.Fatal(err)
	}
	w.mustEffectFinding(t, "fnd_c", "slot_1", 1, "EFFECT_CONFIRMED")
	if err := w.advance(w.execA, t, "slot_1", 1, "UNKNOWN"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.settle(w.outA, t, "slot_1", 1, "fnd_c"), "23", "a finding read before the slot went UNKNOWN")
}

// A985: a release rests on an absence. A finding that reads EFFECT_CONFIRMED releases nothing, even when the decision cites it.
func TestEffectSlotAReleaseRestsOnAnAbsenceAndNeverOnAConfirmation(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.mustEffectFinding(t, "fnd_c", "slot_1", 1, "EFFECT_CONFIRMED")
	w.newDecisionRef(t, "dec_n1", "grt_n1", "slot_1", 1, "fnd_c")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_n1", "dec_n1", "fnd_c"), "23", "a release on a confirmation")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays held: %s", st)
	}
}

// A945, strict: an absence read at the very instant of the slot's last transition proves nothing (equal timestamps count as a trip), and a release is refused when a contrary finding (a confirmation)
// was read between the dispatch and the absence.
func TestEffectSlotTheAbsenceOfA945IsStrict(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	var last time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT updated_at FROM effect_slot WHERE slot_key = 'slot_1' AND slot_epoch = 1`).Scan(&last); err != nil {
		t.Fatal(err)
	}
	_, err := w.outA.Exec(ctx(t), `SELECT effect_slot_record_effect_finding('fnd_eq', 'slot_1', 1, 'EFFECT_ABSENT_CONFIRMED', $1, 'read_eq')`, last)
	wantCode(t, err, "23", "an absence read at the instant of the last transition")

	slotInUnknown(t, w, "slot_2")
	w.mustEffectFinding(t, "fnd_contrary", "slot_2", 1, "EFFECT_CONFIRMED")
	w.mustEffectFinding(t, "fnd_absent", "slot_2", 1, "EFFECT_ABSENT_CONFIRMED")
	w.newDecisionRef(t, "dec_n2", "grt_n2", "slot_2", 1, "fnd_absent")
	wantCode(t, w.release(w.execA, t, "slot_2", 1, "grt_n2", "dec_n2", "fnd_absent"), "23", "a release over a contrary finding")
	if st := w.state(t, "slot_2", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays held: %s", st)
	}
}

// A985: the finding of slice 1 (an absence) is an EFFECT_ABSENT_CONFIRMED finding, and the release it supports is unchanged.
func TestEffectSlotTheAbsenceFindingOfSliceOneReadsEffectAbsentConfirmed(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.released(t, "slot_1", 1, "fnd_1", "dec_n1", "grt_n1")
	var s string
	if err := w.admin.QueryRow(ctx(t), `SELECT effect_state FROM effect_slot_finding WHERE finding_id = 'fnd_1'`).Scan(&s); err != nil || s != "EFFECT_ABSENT_CONFIRMED" {
		t.Fatalf("the finding reads %q: %v", s, err)
	}
	if st := w.state(t, "slot_1", 1); st != "RELEASED" {
		t.Fatalf("the release stands: %s", st)
	}
}
