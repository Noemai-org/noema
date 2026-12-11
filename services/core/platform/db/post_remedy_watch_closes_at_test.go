package db_test

// OUT-06 (A1194, A1198, A1200; REQ-VER-007, REQ-AUD-001; INV-37, INV-21; migration 0067; SYNTHETIC): the database computes where a watch ends. closes_at is opens_at plus the window, opens_at is the instant
// of the opening Record event, and the database reads no clock. It refuses a window of zero or less, an opening event that is not a POST_REMEDY_WATCH_OPENED, and an opening event earlier than the
// remedy's dispatch event. The caller names a window and never a closing instant.

import (
	"testing"
	"time"
)

const windowMs = int64(3 * 24 * 3600 * 1000) // SYNTHETIC: three days, the value of the pack of the benchmark

// dispatched puts the remedy's DISPATCH_ATTEMPTED on the Record, as Execution writes it: object_ref is the grant it spent.
func (w *prwWorld) dispatched(t testing.TB, r remedy, at time.Time) string {
	t.Helper()
	return w.eventOf(t, w.execA, "ten_a", "core-execution", "DISPATCH_ATTEMPTED", at, r.grant)
}

func (w *prwWorld) openWindow(t testing.TB, r remedy, window int64) error {
	t.Helper()
	_, err := w.outA.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, 1, $4, $5, $6)`, r.watch, r.decision, r.slot, r.grant, window, r.opened)
	return err
}

func TestTheDatabaseComputesWhereAWatchEndsFromTheOpeningEventsInstantAndTheWindow(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.dispatched(t, r, r.opens.Add(-time.Minute))
	if err := w.openWindow(t, r, windowMs); err != nil {
		t.Fatalf("open: %v", err)
	}
	var opens, closes time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT opens_at, closes_at FROM post_remedy_watch WHERE post_remedy_watch_id = $1`, r.watch).Scan(&opens, &closes); err != nil {
		t.Fatal(err)
	}
	if !opens.Equal(r.opens) || !closes.Equal(r.opens.Add(time.Duration(windowMs)*time.Millisecond)) {
		t.Fatalf("opens %v closes %v, want the event's instant %v and that instant plus %d ms", opens, closes, r.opens, windowMs)
	}
	// the instant is the Record's and never the database's clock: prwBase is long past, and the watch is still the three days from it
	if !opens.Before(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the test's instant %v is not long past, so it proves nothing about now()", opens)
	}
}

func TestACallerCannotNameAClosingInstant(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.dispatched(t, r, r.opens.Add(-time.Minute))
	_, err := w.outA.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, 1, $4, $5, $6, $7)`, r.watch, r.decision, r.slot, r.grant, r.opens, r.closes, r.opened)
	wantState(t, err, "42") // the function of eight arguments (a closing instant) is gone
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("%d watches, want none", n)
	}
}

func TestAWindowOfZeroOrLessOrNoneIsRefusedAndOpensNothing(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.dispatched(t, r, r.opens.Add(-time.Minute))
	for name, window := range map[string]int64{"zero": 0, "negative": -1, "a day back": -86400000} {
		wantState(t, w.openWindow(t, r, window), "23")
		if n := w.countWatches(t); n != 0 {
			t.Fatalf("%s: %d watches, want none", name, n)
		}
	}
	_, err := w.outA.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, 1, $4, NULL, $5)`, r.watch, r.decision, r.slot, r.grant, r.opened)
	wantState(t, err, "23")
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("a window of none: %d watches, want none", n)
	}
}

func TestAnOpeningEventEarlierThanTheRemedysDispatchIsRefused(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.dispatched(t, r, r.opens.Add(time.Second)) // the dispatch is after the event that opens the watch
	wantState(t, w.openWindow(t, r, windowMs), "23")
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("%d watches, want none", n)
	}
	// at the same instant is not earlier: the watch opens
	r2 := w.remedy(t, 2)
	w.dispatched(t, r2, r2.opens)
	if err := w.openWindow(t, r2, windowMs); err != nil {
		t.Fatalf("an opening at the instant of the dispatch: %v", err)
	}
}

func TestARemedyWithNoDispatchOnTheRecordHasNoWatch(t *testing.T) {
	w := newPRWWorld(t)
	w.noDispatch = true
	r := w.remedy(t, 1) // the slot is DISPATCHED but no DISPATCH_ATTEMPTED is on the Record
	w.noDispatch = false
	wantState(t, w.openWindow(t, r, windowMs), "23")
	other := w.remedy(t, 2)
	w.dispatched(t, other, other.opens.Add(-time.Minute)) // another grant's dispatch is not this remedy's
	wantState(t, w.openWindow(t, r, windowMs), "23")
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("%d watches, want none", n)
	}
}

func (w *prwWorld) countWatches(t testing.TB) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
