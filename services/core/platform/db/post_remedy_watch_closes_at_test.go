package db_test

// OUT-06 (A1194, A1198, A1200, A1217; REQ-VER-007, REQ-AUD-001; INV-37, INV-21; migration 0067; SYNTHETIC): a watch's window is the opening Record event's. Outcome computes closes_at once, from the pack's
// window, and writes opens_at and closes_at in the event's payload under its own Record key; post_remedy_watch_open takes neither a window nor a closing instant and copies both from the payload, and
// the database reads no clock. It refuses an event whose closes_at is not later than its opens_at, one that names no times, a row whose times differ from the event's (for any writer), an opening event
// that is not a POST_REMEDY_WATCH_OPENED, and one earlier than the remedy's dispatch event.

import (
	"strings"
	"testing"
	"time"
)

const windowThreeDays = 3 * 24 * time.Hour // SYNTHETIC: three days, the value of the pack of the benchmark

// dispatched puts the remedy's DISPATCH_ATTEMPTED on the Record, as Execution writes it: object_ref is the grant it spent.
func (w *prwWorld) dispatched(t testing.TB, r remedy, at time.Time) string {
	t.Helper()
	return w.eventOf(t, w.execA, "ten_a", "core-execution", "DISPATCH_ATTEMPTED", at, r.grant)
}

// openedWith writes another opening event for the remedy, with the payload members given, and returns the remedy that names it.
func (w *prwWorld) openedWith(t testing.TB, r remedy, payload map[string]any) remedy {
	t.Helper()
	x := r
	var p any // an untyped nil is no payload; a nil map would be the JSON null
	if payload != nil {
		p = payload
	}
	x.opened = w.eventP(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_OPENED", r.opens, "slot_prw1", p)
	return x
}

func (w *prwWorld) openedPayload(r remedy, opens, closes any) map[string]any {
	return map[string]any{"post_remedy_watch_id": r.watch, "decision_id": r.decision, "slot_key": r.slot, "grant_id": r.grant, "opens_at": opens, "closes_at": closes}
}

func (w *prwWorld) storedTimes(t testing.TB, watch string) (opens, closes time.Time) {
	t.Helper()
	if err := w.admin.QueryRow(ctx(t), `SELECT opens_at, closes_at FROM post_remedy_watch WHERE post_remedy_watch_id = $1`, watch).Scan(&opens, &closes); err != nil {
		t.Fatal(err)
	}
	return opens, closes
}

func TestTheWatchCopiesItsOpensAtAndClosesAtFromTheOpeningEventsPayload(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedyClosing(t, 1, prwBase.Add(windowThreeDays))
	w.mustOpen(t, r)
	opens, closes := w.storedTimes(t, r.watch)
	if !opens.Equal(prwBase) || !closes.Equal(prwBase.Add(windowThreeDays)) {
		t.Fatalf("opens %v closes %v, want the payload's %v and %v", opens, closes, prwBase, prwBase.Add(windowThreeDays))
	}
	// the instants are the Record's and never the database's clock: prwBase is long past, and the watch is still the three days from it
	if !opens.Before(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the test's instant %v is not long past, so it proves nothing about now()", opens)
	}
}

func TestNoCallerCanNameAWindowOrAClosingInstant(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	_, err := w.outA.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, 1, $4, $5::bigint, $6)`, r.watch, r.decision, r.slot, r.grant, int64(3600000), r.opened)
	wantState(t, err, "42") // the function that takes a window (milliseconds) is gone
	_, err = w.outA.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, 1, $4, $5, $6, $7)`, r.watch, r.decision, r.slot, r.grant, r.opens, r.closes, r.opened)
	wantState(t, err, "42") // and the one that takes both instants
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("%d watches, want none", n)
	}
}

func TestAnOpeningEventWhoseClosesAtIsNotLaterThanItsOpensAtIsRefused(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	for name, closes := range map[string]time.Time{"equal": prwBase, "a millisecond earlier": prwBase.Add(-time.Millisecond), "a day earlier": prwBase.Add(-24 * time.Hour)} {
		x := w.openedWith(t, r, w.openedPayload(r, prwBase.Format(prwStamp), closes.Format(prwStamp)))
		wantState(t, w.open(w.outA, t, x), "23")
		if n := w.countWatches(t); n != 0 {
			t.Fatalf("%s: %d watches, want none", name, n)
		}
	}
	x := w.openedWith(t, r, w.openedPayload(r, prwBase.Format(prwStamp), prwBase.Add(time.Millisecond).Format(prwStamp))) // a millisecond later is a window
	if err := w.open(w.outA, t, x); err != nil {
		t.Fatalf("a window of one millisecond: %v", err)
	}
}

func TestAnOpeningEventThatNamesNoTimesOrMalformedOnesIsRefused(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	good := prwBase.Add(time.Hour).Format(prwStamp)
	base := prwBase.Format(prwStamp)
	for name, payload := range map[string]map[string]any{
		"no payload":         nil,
		"no closes_at":       {"post_remedy_watch_id": r.watch, "opens_at": base},
		"no opens_at":        {"post_remedy_watch_id": r.watch, "closes_at": good},
		"closes_at not text": w.openedPayload(r, base, 1765443600000),
		"closes_at null":     w.openedPayload(r, base, nil),
		"closes_at words":    w.openedPayload(r, base, "tomorrow"),
		"opens_at words":     w.openedPayload(r, "yesterday", good),
	} {
		x := w.openedWith(t, r, payload)
		wantState(t, w.open(w.outA, t, x), "23")
		if n := w.countWatches(t); n != 0 {
			t.Fatalf("%s: %d watches, want none", name, n)
		}
	}
}

// A1217: "a watch whose times differ from the event's". post_remedy_watch_open copies, so it cannot differ; the guard on the table says the same to any other writer that can reach it: the writer here is
// the superuser of the test, mapped to the tenant inside a transaction that is rolled back (the guard reads the Record as the calling login's tenant, and an unmapped login fails closed), and the
// trigger is ENABLE ALWAYS.
func TestAWatchRowWhoseTimesDifferFromTheOpeningEventsIsRefusedWhoeverWritesIt(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedyClosing(t, 1, prwBase.Add(windowThreeDays))
	tx, err := w.admin.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO tenant_login (login_role, power, tenant_id) VALUES (session_user, 'outcome', 'ten_a')`); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO post_remedy_watch (post_remedy_watch_id, tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, opened_event_id) VALUES ($1, 'ten_a', $2, $3, 1, $4, $5, $6, 'OPEN', $7)`
	for name, times := range map[string][2]time.Time{
		"closes_at an hour later":      {prwBase, prwBase.Add(windowThreeDays + time.Hour)},
		"closes_at a millisecond off":  {prwBase, prwBase.Add(windowThreeDays + time.Millisecond)},
		"closes_at the shorter window": {prwBase, prwBase.Add(time.Hour)},
		"opens_at a millisecond off":   {prwBase.Add(time.Millisecond), prwBase.Add(windowThreeDays)},
	} {
		if _, err := tx.Exec(ctx(t), `SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(ctx(t), insert, r.watch, r.decision, r.slot, r.grant, times[0], times[1], r.opened)
		wantState(t, err, "23")
		if err != nil && strings.HasPrefix(name, "closes_at") && !strings.Contains(err.Error(), "opening event") {
			t.Errorf("%s: the refusal does not name the opening event: %v", name, err)
		}
		if _, err := tx.Exec(ctx(t), `ROLLBACK TO SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
	}
	// the control: the event's own times go in through the same statement, so the refusals above are about the times and nothing else
	if _, err := tx.Exec(ctx(t), insert, r.watch, r.decision, r.slot, r.grant, prwBase, prwBase.Add(windowThreeDays), r.opened); err != nil {
		t.Fatalf("the event's own times: %v", err)
	}
}

func TestAnOpeningEventEarlierThanTheRemedysDispatchIsRefused(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.dispatched(t, r, r.opens.Add(time.Second)) // a later dispatch of the same grant: the latest is after the event that opens the watch
	wantState(t, w.open(w.outA, t, r), "23")
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("%d watches, want none", n)
	}
	// at the same instant is not earlier: the watch opens
	r2 := w.remedy(t, 2)
	w.dispatched(t, r2, r2.opens)
	if err := w.open(w.outA, t, r2); err != nil {
		t.Fatalf("an opening at the instant of the dispatch: %v", err)
	}
}

func TestARemedyWithNoDispatchOnTheRecordHasNoWatch(t *testing.T) {
	w := newPRWWorld(t)
	w.noDispatch = true
	r := w.remedy(t, 1) // the slot is DISPATCHED but no DISPATCH_ATTEMPTED is on the Record
	w.noDispatch = false
	wantState(t, w.open(w.outA, t, r), "23")
	other := w.remedy(t, 2)
	w.dispatched(t, other, other.opens.Add(-time.Minute)) // another grant's dispatch is not this remedy's
	wantState(t, w.open(w.outA, t, r), "23")
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("%d watches, want none", n)
	}
}

// A1211, A1217: the lookup of the dispatch event by (tenant, type, object_ref) has a named index, so the watch's open does not read the Record's rows one by one.
func TestTheRecordHasANamedIndexOnTenantEventTypeAndObjectRef(t *testing.T) {
	w := newPRWWorld(t)
	var def string
	if err := w.admin.QueryRow(ctx(t), `SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename = 'record_event' AND indexname = 'record_event_type_object_idx'`).Scan(&def); err != nil {
		t.Fatalf("the index record_event_type_object_idx: %v", err)
	}
	if !strings.Contains(def, "(tenant_id, event_type, object_ref)") {
		t.Fatalf("the index is %q, want it on (tenant_id, event_type, object_ref)", def)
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
