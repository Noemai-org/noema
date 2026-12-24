package db_test

// EXE-14 (REQ-EXE-009; INV-31, INV-37, AGENT-08), ruling A1026 of the Architect (SR's stricter reading on noema#1380): any EFFECT_CONFIRMED finding for the slot's epoch, read at any time
// before the release, refuses the release, not only one read before the absence. And `settle_finding_id` is a composite foreign key to the finding table: a settling finding is a stored finding
// of the same tenant. 0059 is merged and never edited; migration 0062 replaces the release function's condition and adds the key. SYNTHETIC data only.
//
// Honest labels. The first and second tests are the reds of this change (a confirmation read after the absence releases on 0059; a settle id that names no finding is accepted on 0059). The third
// documents that the table still cannot be truncated once the key exists, and passes either way.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// A1026, INV-31, INV-37: the confirmation is read AFTER the absence, and before the release. The release is refused: the original may have happened, and the next epoch would correct it twice.
func TestEffectSlotAConfirmationReadAfterTheAbsenceRefusesTheRelease(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.mustEffectFinding(t, "fnd_absent", "slot_1", 1, "EFFECT_ABSENT_CONFIRMED")
	w.mustEffectFinding(t, "fnd_after", "slot_1", 1, "EFFECT_CONFIRMED")
	w.newDecisionRef(t, "dec_n1", "grt_n1", "slot_1", 1, "fnd_absent")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_n1", "dec_n1", "fnd_absent"), "23", "a release over a confirmation read after the absence")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays held: %s", st)
	}
}

// A1026: a confirmation of ANOTHER epoch of the slot does not refuse a release of this one (the rule is for the slot's epoch), and an absence with no confirmation still releases.
func TestEffectSlotAConfirmationOfAnotherSlotDoesNotRefuseTheRelease(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	slotInUnknown(t, w, "slot_2")
	w.mustEffectFinding(t, "fnd_other", "slot_2", 1, "EFFECT_CONFIRMED")
	w.released(t, "slot_1", 1, "fnd_1", "dec_n1", "grt_n1")
	if st := w.state(t, "slot_1", 1); st != "RELEASED" {
		t.Fatalf("a confirmation of another slot refuses nothing here: %s", st)
	}
}

// A1026: `settle_finding_id` is a composite foreign key (tenant_id, settle_finding_id) to effect_slot_finding. The function is the only legitimate writer and checks the finding, but the table
// itself refuses an id that names no stored finding of the tenant, even for the owner, and a finding of another tenant is not one.
func TestEffectSlotTheSettlingFindingIsAStoredFindingOfTheSameTenant(t *testing.T) {
	admin, dsn := migratedDSN(t)
	w := newSlotWorldOn(t, admin, dsn)
	slotInUnknown(t, w, "slot_1")
	_, err := w.admin.Exec(ctx(t), `UPDATE effect_slot SET state = 'APPLIED', settle_finding_id = 'fnd_none' WHERE slot_key = 'slot_1' AND slot_epoch = 1`)
	wantCode(t, err, "23503", "a settling finding that names no stored finding")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays UNKNOWN: %s", st)
	}

	outB := testpg.TenantLogin(t, admin, dsn, "outcome_rw", "ten_b")
	if _, err := w.reserve(t, w.execB, "slot_b", revCap, "lk_b", "grt_b1", "dec_b1"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		if err := w.advance(w.execB, t, "slot_b", 1, to); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.effectFinding(outB, t, "fnd_b", "slot_b", 1, "EFFECT_CONFIRMED"); err != nil {
		t.Fatalf("tenant B's own finding: %v", err)
	}
	_, err = w.admin.Exec(ctx(t), `UPDATE effect_slot SET state = 'APPLIED', settle_finding_id = 'fnd_b' WHERE slot_key = 'slot_1' AND slot_epoch = 1 AND tenant_id = 'ten_a'`)
	wantCode(t, err, "23503", "a settling finding of another tenant")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays UNKNOWN: %s", st)
	}
}

// A1026: with the key in place a finding table referenced by another table cannot be truncated at all (0A000) and the trigger still covers update and delete; the table stays append-only.
func TestEffectSlotTheFindingTableStaysAppendOnlyWithTheKey(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.mustEffectFinding(t, "fnd_c", "slot_1", 1, "EFFECT_CONFIRMED")
	_, err := w.admin.Exec(ctx(t), `UPDATE effect_slot_finding SET read_ref = 'x'`)
	wantCode(t, err, "23", "the owner cannot update a finding")
	_, err = w.admin.Exec(ctx(t), `DELETE FROM effect_slot_finding`)
	wantCode(t, err, "23", "the owner cannot delete a finding")
	if _, err := w.admin.Exec(ctx(t), `TRUNCATE effect_slot_finding`); err == nil {
		t.Fatal("the owner truncated the finding table")
	}
}
