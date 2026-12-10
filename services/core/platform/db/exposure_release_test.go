package db_test

// TRU-17 slice 4, migration 0052 (A893, A879; REQ-TRU-014, INV-32, REQ-AUD-001, REQ-SEC-004): the exposure meter counts every remedy and gives room back only in the two ways A893 names.
// EXPOSURE_RELEASED: the late-arrival watch on the original closes with no late success (WATCH_CLOSED), or the remedy is undone with CORRECTION_CONFIRMED (REMEDY_UNDONE).
// EXPOSURE_RECORDED: a late success arrived; the room stays taken until the remedy is undone. Both are rows beside the insert-only reservation, never an edit of it. SYNTHETIC.

import "testing"

func (w *cfWorld) release(decision, reason string) (used, limit int64, err error) {
	c, cancel := cfCtx()
	defer cancel()
	err = w.trustA.QueryRow(c, `SELECT used_magnitude, limit_magnitude FROM exposure_release($1, $2)`, decision, reason).Scan(&used, &limit)
	return
}

func (w *cfWorld) lateSuccess(decision string) (used, limit int64, err error) {
	c, cancel := cfCtx()
	defer cancel()
	err = w.trustA.QueryRow(c, `SELECT used_magnitude, limit_magnitude FROM exposure_record_late($1)`, decision).Scan(&used, &limit)
	return
}

func meterWithTwo(t *testing.T) *cfWorld {
	t.Helper()
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		d string
		n int64
	}{{"dec_1", 300}, {"dec_2", 500}} {
		if _, _, err := w.reserveAs("ten_a", "NGN", r.n, r.d); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// A893: a watch that closes with no late success gives the room back, and the room is usable at once; a reservation that did not fit before now fits.
func TestAWatchThatClosesWithNoLateSuccessGivesTheRoomBack(t *testing.T) {
	w := meterWithTwo(t)
	if _, _, err := w.reserveAs("ten_a", "NGN", 300, "dec_3"); err == nil {
		t.Fatal("300 more fits in 1000 with 800 used")
	}
	if used, limit, err := w.release("dec_1", "WATCH_CLOSED"); err != nil || used != 500 || limit != 1000 {
		t.Fatalf("after the release: used %d limit %d, %v; want 500 of 1000", used, limit, err)
	}
	if used, _, err := w.read("ten_a", "NGN"); err != nil || used != 500 {
		t.Fatalf("read back: used %d, %v", used, err)
	}
	if used, _, err := w.reserveAs("ten_a", "NGN", 500, "dec_3"); err != nil || used != 1000 {
		t.Fatalf("the freed room is usable: used %d, %v", used, err)
	}
}

// A893: an undone remedy (CORRECTION_CONFIRMED) gives the room back, also after a late success was recorded for it.
func TestAnUndoneRemedyGivesTheRoomBackEvenAfterALateSuccess(t *testing.T) {
	w := meterWithTwo(t)
	if used, _, err := w.lateSuccess("dec_1"); err != nil || used != 800 {
		t.Fatalf("a late success changes nothing on the meter: used %d, %v", used, err)
	}
	if used, _, err := w.release("dec_1", "REMEDY_UNDONE"); err != nil || used != 500 {
		t.Fatalf("after the undo: used %d, %v; want 500", used, err)
	}
}

// A893: EXPOSURE_RECORDED, a late success: the room stays taken. A watch that closed does not release it (it did not close with no late success), and the meter does not move.
func TestALateSuccessKeepsTheRoomTakenAndTheWatchCannotReleaseIt(t *testing.T) {
	w := meterWithTwo(t)
	if used, _, err := w.lateSuccess("dec_1"); err != nil || used != 800 {
		t.Fatalf("late success: used %d, %v; want 800 (the room stays taken)", used, err)
	}
	_, _, err := w.release("dec_1", "WATCH_CLOSED")
	wantSQLState(t, err, "23X04")
	if used, _, err := w.read("ten_a", "NGN"); err != nil || used != 800 {
		t.Fatalf("after the refused release: used %d, %v; want 800", used, err)
	}
}

// A893: a release rests on a reservation that exists, in one of the two reasons; nothing else frees room.
func TestOnlyAnExistingReservationIsReleasedForOneOfTheTwoReasons(t *testing.T) {
	w := meterWithTwo(t)
	_, _, err := w.release("dec_9", "WATCH_CLOSED")
	wantSQLState(t, err, "23X03")
	_, _, err = w.lateSuccess("dec_9")
	wantSQLState(t, err, "23X03")
	for _, reason := range []string{"", "INCIDENT_CLOSED", "watch_closed", "WATCH_CLOSED ", "OTHER"} {
		_, _, err = w.release("dec_1", reason)
		wantState(t, err, "23")
	}
	if used, _, err := w.read("ten_a", "NGN"); err != nil || used != 800 {
		t.Fatalf("used %d, %v; want 800 after the refusals", used, err)
	}
}

// INV-21: a release is counted once. The same release again returns the meter as it stands; another reason for a released reservation is refused; a late success on a released reservation
// is refused (the watch had closed: the case is escalated, not absorbed).
func TestAReleaseIsCountedOnceAndAReleasedReservationTakesNoLateSuccess(t *testing.T) {
	w := meterWithTwo(t)
	if _, _, err := w.release("dec_1", "WATCH_CLOSED"); err != nil {
		t.Fatal(err)
	}
	if used, _, err := w.release("dec_1", "WATCH_CLOSED"); err != nil || used != 500 {
		t.Fatalf("the same release again: used %d, %v; want 500, counted once", used, err)
	}
	_, _, err := w.release("dec_1", "REMEDY_UNDONE")
	wantState(t, err, "23")
	_, _, err = w.lateSuccess("dec_1")
	wantSQLState(t, err, "23X05")
	if used, _, err := w.lateSuccess("dec_2"); err != nil || used != 500 {
		t.Fatalf("a late success for another reservation: used %d, %v", used, err)
	}
	if used, _, err := w.lateSuccess("dec_2"); err != nil || used != 500 {
		t.Fatalf("the same late success again: used %d, %v; want counted once", used, err)
	}
}

// A1010, P2 1 (C2's read of 0052): a replay of the spend of a released reservation is refused. Counted once is right (INV-21), but answering success would tell the caller that room is held when
// it is not: the released decision is out of the sum, so other remedies could fill the envelope and its remedy would then go past it. The meter and the entries are unchanged by the refusal.
func TestAReplayedSpendOfAReleasedReservationIsRefused(t *testing.T) {
	w := meterWithTwo(t)
	if _, _, err := w.release("dec_1", "WATCH_CLOSED"); err != nil {
		t.Fatal(err)
	}
	_, _, err := w.reserveAs("ten_a", "NGN", 300, "dec_1")
	wantSQLState(t, err, "23X06")
	if used, _, err := w.read("ten_a", "NGN"); err != nil || used != 500 {
		t.Fatalf("after the refused replay: used %d, %v; want 500", used, err)
	}
	if n := countRows(t, w.admin, "exposure_entry"); n != 2 {
		t.Fatalf("%d entries, want 2", n)
	}
}

// REQ-SEC-004, INV-12: the tenant is the login's. Another tenant's login releases nothing of this tenant's; Execution has no privilege; no role edits the new tables.
func TestReleasesAreTheTenantsOwnAndNobodyEditsThem(t *testing.T) {
	w := meterWithTwo(t)
	c, cancel := cfCtx()
	defer cancel()
	_, err := w.trustB.Exec(c, `SELECT * FROM exposure_release('dec_1', 'WATCH_CLOSED')`)
	wantSQLState(t, err, "23X03")
	_, err = w.trustB.Exec(c, `SELECT * FROM exposure_record_late('dec_1')`)
	wantSQLState(t, err, "23X03")
	_, err = w.execA.Exec(c, `SELECT * FROM exposure_release('dec_1', 'WATCH_CLOSED')`)
	wantRefused(t, err)
	_, err = w.execA.Exec(c, `SELECT * FROM exposure_record_late('dec_1')`)
	wantRefused(t, err)
	if _, _, err := w.release("dec_1", "WATCH_CLOSED"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.lateSuccess("dec_2"); err != nil {
		t.Fatal(err)
	}
	// C2's P2 5 (A1010): a reservation that has neither a release nor a late success, so a row for it is complete and could only be refused by the privilege (42501), never by a constraint.
	if _, _, err := w.reserveAs("ten_a", "NGN", 100, "dec_3"); err != nil {
		t.Fatal(err)
	}
	for tbl, row := range map[string]string{
		"exposure_release":      `INSERT INTO exposure_release (tenant_id, decision_id, reason) VALUES ('ten_a', 'dec_3', 'WATCH_CLOSED')`,
		"exposure_late_success": `INSERT INTO exposure_late_success (tenant_id, decision_id) VALUES ('ten_a', 'dec_3')`,
	} {
		_, err := w.trustA.Exec(c, row)
		wantSQLState(t, err, "42501")
		_, err = w.execA.Exec(c, row)
		wantSQLState(t, err, "42501")
		if n := countRows(t, w.admin, tbl+" WHERE decision_id = 'dec_3'"); n != 0 {
			t.Fatalf("%s holds %d rows for dec_3 after the refusals", tbl, n)
		}
	}
	for _, tbl := range []string{"exposure_release", "exposure_late_success"} {
		for _, stmt := range []string{`UPDATE ` + tbl + ` SET tenant_id = tenant_id`, `DELETE FROM ` + tbl, `TRUNCATE ` + tbl} {
			if _, err := w.admin.Exec(c, stmt); err == nil {
				t.Errorf("%s was allowed", stmt)
			}
			if _, err := w.trustA.Exec(c, stmt); err == nil {
				t.Errorf("%s was allowed to Trust", stmt)
			}
		}
		var enabled, forced bool
		if err := w.admin.QueryRow(c, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = ('public.' || $1)::regclass`, tbl).Scan(&enabled, &forced); err != nil || !enabled || !forced {
			t.Errorf("%s: row security enabled=%v forced=%v: %v", tbl, enabled, forced, err)
		}
	}
}
