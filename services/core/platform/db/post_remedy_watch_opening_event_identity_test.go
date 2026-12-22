package db_test

// OUT-06 (A1194, A1217; follow-up of noema#1508, finding F1 of C1's read; REQ-VER-007, REQ-AUD-001; INV-37, INV-21; migration 0069; SYNTHETIC): the opening Record event a watch copies its window from is
// THIS remedy's. The event's payload names the watch, the decision, the slot and the grant (record-event.v4 PostRemedyWatchOpenedPayload, all required), and post_remedy_watch_open refuses an event whose
// members are not the call's, so one remedy's event never gives another remedy its window. The guard on the table says the same to any other writer (ENABLE ALWAYS).

import (
	"testing"
	"time"
)

// A remedy's own opening event opens its watch; another remedy's event does not, and nothing is written.
func TestARemedyCannotOpenItsWatchWithAnotherRemedysOpeningEvent(t *testing.T) {
	w := newPRWWorld(t)
	a := w.remedyClosing(t, 1, prwBase.Add(windowThreeDays))
	b := w.remedyClosing(t, 2, prwBase.Add(time.Hour))
	x := b
	x.opened = a.opened // remedy B names remedy A's event: the three-day window would be B's
	wantState(t, w.open(w.outA, t, x), "23")
	if n := w.countWatches(t); n != 0 {
		t.Fatalf("%d watches, want none", n)
	}
	// the controls: each remedy opens with its own event, and keeps its own window
	w.mustOpen(t, a)
	w.mustOpen(t, b)
	if _, closes := w.storedTimes(t, b.watch); !closes.Equal(prwBase.Add(time.Hour)) {
		t.Fatalf("remedy B closes at %v, want its own %v", closes, prwBase.Add(time.Hour))
	}
}

// Each member of the payload is compared: a payload that names another watch, decision, slot or grant, leaves a member out, or gives it as something that is not text, opens nothing.
func TestAnOpeningEventThatDoesNotNameThisRemedyOnEachMemberIsRefused(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	other := w.remedy(t, 2)
	opens, closes := prwBase.Format(prwStamp), prwBase.Add(time.Hour).Format(prwStamp)
	cases := map[string]func(p map[string]any){
		"another watch":         func(p map[string]any) { p["post_remedy_watch_id"] = other.watch },
		"another decision":      func(p map[string]any) { p["decision_id"] = other.decision },
		"another slot":          func(p map[string]any) { p["slot_key"] = other.slot },
		"another grant":         func(p map[string]any) { p["grant_id"] = other.grant },
		"no watch":              func(p map[string]any) { delete(p, "post_remedy_watch_id") },
		"no decision":           func(p map[string]any) { delete(p, "decision_id") },
		"no slot":               func(p map[string]any) { delete(p, "slot_key") },
		"no grant":              func(p map[string]any) { delete(p, "grant_id") },
		"a number as the grant": func(p map[string]any) { p["grant_id"] = 7 },
		"null as the slot":      func(p map[string]any) { p["slot_key"] = nil },
	}
	for name, mutate := range cases {
		p := w.openedPayload(r, opens, closes)
		mutate(p)
		x := w.openedWith(t, r, p)
		wantState(t, w.open(w.outA, t, x), "23")
		if n := w.countWatches(t); n != 0 {
			t.Fatalf("%s: %d watches, want none", name, n)
		}
	}
	// the control: the same statement with this remedy's own members opens the watch, so every refusal above is about the member
	x := w.openedWith(t, r, w.openedPayload(r, opens, closes))
	if err := w.open(w.outA, t, x); err != nil {
		t.Fatalf("the remedy's own members: %v", err)
	}
}

// The guard on the table is the second line, for any writer: a row that names a watch the event does not name is refused.
func TestAWatchRowThatTheOpeningEventDoesNotNameIsRefusedWhoeverWritesIt(t *testing.T) {
	w := newPRWWorld(t)
	a := w.remedyClosing(t, 1, prwBase.Add(windowThreeDays))
	b := w.remedyClosing(t, 2, prwBase.Add(windowThreeDays))
	tx, err := w.admin.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO tenant_login (login_role, power, tenant_id) VALUES (session_user, 'outcome', 'ten_a')`); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO post_remedy_watch (post_remedy_watch_id, tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, opened_event_id) VALUES ($1, 'ten_a', $2, $3, 1, $4, $5, $6, 'OPEN', $7)`
	if _, err := tx.Exec(ctx(t), `SAVEPOINT s`); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx(t), insert, b.watch, b.decision, b.slot, b.grant, prwBase, prwBase.Add(windowThreeDays), a.opened) // the times are A's event's, the members are B's
	wantState(t, err, "23")
	if _, err := tx.Exec(ctx(t), `ROLLBACK TO SAVEPOINT s`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), insert, a.watch, a.decision, a.slot, a.grant, prwBase, prwBase.Add(windowThreeDays), a.opened); err != nil {
		t.Fatalf("the event's own remedy: %v", err)
	}
}
