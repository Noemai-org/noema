package db_test

// EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12; A866, A1002, A1769, A1826; SYNTHETIC): one test after the whole chain of kill-switch-scope migrations (0055, 0073,
// 0121, 0123). It asserts the three properties together: (1) an engage and a clear stamp `last_engaged_at` from the database's clock, and it never moves back (0123, in
// kill_switch_scope_apply_t); (2) a repeat that changes no state leaves `changed_by`, `changed_at` and `last_engaged_at` alone, through the admin function and through the tripwire's
// engage function (0073 and 0123 in apply, 0121 in engage); (3) kill_switch_scope_engage_t sets `last_engaged_at` when it engages a clear scope (0121).

import (
	"strings"
	"testing"
	"time"
)

// REQ-EXE-008, INV-03, INV-12 (A1769, A1826): the epoch stamping, the repeat that keeps the attribution, and last_engaged_at set by the engage path, after the whole chain.
func TestAfterTheWholeChainBothPathsStampTheEpochAndARepeatKeepsTheAttribution(t *testing.T) {
	admin, ctl, _, exec, _ := scopeWorld(t)
	type row struct {
		by        string
		at, epoch time.Time
		engaged   bool
	}
	read := func() row {
		t.Helper()
		var r row
		if err := admin.QueryRow(ctx(t), `SELECT changed_by, changed_at, last_engaged_at, engaged FROM kill_switch_scope WHERE tenant_id = 'ten_a' AND scope_kind = 'CAPABILITY' AND scope_key = 'syn.cap.chain'`).Scan(&r.by, &r.at, &r.epoch, &r.engaged); err != nil {
			t.Fatal(err)
		}
		return r
	}
	same := func(a, b row) bool {
		return a.by == b.by && a.at.Equal(b.at) && a.epoch.Equal(b.epoch) && a.engaged == b.engaged
	}
	// mark the row as another operator's last change, as a second login of the same tenant would have left it
	mark := func() row {
		t.Helper()
		if _, err := admin.Exec(ctx(t), `UPDATE kill_switch_scope SET changed_by = 'earlier_operator', changed_at = now() - interval '1 hour' WHERE tenant_id = 'ten_a' AND scope_kind = 'CAPABILITY' AND scope_key = 'syn.cap.chain'`); err != nil {
			t.Fatal(err)
		}
		return read()
	}
	recent := func(what string, at time.Time) {
		t.Helper()
		var ok bool
		if err := admin.QueryRow(ctx(t), `SELECT $1::timestamptz > now() - interval '1 minute' AND $1::timestamptz <= clock_timestamp()`, at).Scan(&ok); err != nil || !ok {
			t.Fatalf("%s left last_engaged_at %v (recent %v, %v); want the database's clock", what, at, ok, err)
		}
	}
	repeat := func(what string, call func() (bool, error), wantPrev bool) {
		t.Helper()
		before := mark()
		if prev, err := call(); err != nil || prev != wantPrev {
			t.Fatalf("%s: previous %v, %v; want %v", what, prev, err, wantPrev)
		}
		if after := read(); !same(after, before) {
			t.Fatalf("%s moved the row: %+v, want %+v", what, after, before)
		}
	}
	engageExec := func() (bool, error) { return engage(t, exec, "CAPABILITY", "syn.cap.chain") }
	applyCtl := func(on bool) func() (bool, error) {
		return func() (bool, error) { return apply(t, ctl, "CAPABILITY", "syn.cap.chain", on) }
	}

	// (3) the tripwire's engage of a scope never seen stamps last_engaged_at and names the execution login
	if prev, err := engageExec(); err != nil || prev {
		t.Fatalf("first engage through the engage path: previous %v, %v; want false", prev, err)
	}
	first := read()
	recent("an engage through kill_switch_scope_engage_t", first.epoch)
	if !first.engaged || !strings.HasPrefix(first.by, "execution_rw__ten_a_") {
		t.Fatalf("after the engage path: %+v; want engaged and named by the execution login", first)
	}
	// (2) a repeat engage, through either path, changes nothing
	repeat("a repeat engage through kill_switch_scope_engage_t", engageExec, true)
	repeat("a repeat engage through kill_switch_scope_apply_t", applyCtl(true), true)

	// (1) a clear never moves the epoch back (0123 moves it on, to the clear); the admin's next engage moves it; a repeat clear changes nothing
	if _, err := applyCtl(false)(); err != nil {
		t.Fatal(err)
	}
	if cleared := read(); cleared.engaged || cleared.epoch.Before(first.epoch) || !strings.HasPrefix(cleared.by, "record_emitter__ten_a_") {
		t.Fatalf("a clear: %+v; want clear, last_engaged_at not before %v, named by the admin login", cleared, first.epoch)
	}
	repeat("a repeat clear through kill_switch_scope_apply_t", applyCtl(false), false)
	if _, err := applyCtl(true)(); err != nil {
		t.Fatal(err)
	}
	second := read()
	recent("an engage through kill_switch_scope_apply_t", second.epoch)
	if !second.epoch.After(first.epoch) {
		t.Fatalf("the admin's engage after a clear left last_engaged_at at %v (was %v); want it to move", second.epoch, first.epoch)
	}

	// (3) once more through the engage path after a clear: the epoch moves again
	if _, err := applyCtl(false)(); err != nil {
		t.Fatal(err)
	}
	if prev, err := engageExec(); err != nil || prev {
		t.Fatalf("engage path after a clear: previous %v, %v; want false", prev, err)
	}
	if third := read(); !third.epoch.After(second.epoch) {
		t.Fatalf("the engage path after a clear left last_engaged_at at %v (was %v); want it to move", third.epoch, second.epoch)
	}
}
