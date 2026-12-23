package db_test

// EXE-12 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-12; A866, A1769, A1826; SYNTHETIC): after the whole chain of migrations (0055, 0073, 0074) kill_switch_scope_apply_t keeps both
// properties its replacements added. 0073 stamps `last_engaged_at` at an engage that finds the scope clear; 0074 runs after it and replaces the same function, so 0074 must carry the
// stamping forward as well as its own guard (a repeat that changes no state writes nothing).

import (
	"testing"
	"time"
)

// REQ-EXE-008, INV-03 (A1769, A1826): an engage through the replaced function stamps last_engaged_at from the database's clock; a repeat engage and a repeat clear leave changed_by,
// changed_at and last_engaged_at as the last real change set them; a clear keeps last_engaged_at.
func TestAfterTheWholeChainAnEngageStampsTheEpochAndARepeatKeepsTheAttribution(t *testing.T) {
	admin, ctl, _, _, _ := scopeWorld(t)
	type row struct {
		by        string
		at, epoch time.Time
		engaged   bool
	}
	read := func() row {
		t.Helper()
		var r row
		if err := admin.QueryRow(ctx(t), `SELECT changed_by, changed_at, last_engaged_at, engaged FROM kill_switch_scope WHERE tenant_id = 'ten_a' AND scope_kind = 'PRINCIPAL' AND scope_key = 'prn_chain'`).Scan(&r.by, &r.at, &r.epoch, &r.engaged); err != nil {
			t.Fatal(err)
		}
		return r
	}
	// mark the row as another operator's last change, as a second admin login of the same tenant would have left it
	mark := func() row {
		t.Helper()
		if _, err := admin.Exec(ctx(t), `UPDATE kill_switch_scope SET changed_by = 'earlier_operator', changed_at = now() - interval '1 hour' WHERE tenant_id = 'ten_a' AND scope_kind = 'PRINCIPAL' AND scope_key = 'prn_chain'`); err != nil {
			t.Fatal(err)
		}
		return read()
	}
	same := func(a, b row) bool {
		return a.by == b.by && a.at.Equal(b.at) && a.epoch.Equal(b.epoch) && a.engaged == b.engaged
	}

	if prev, err := apply(t, ctl, "PRINCIPAL", "prn_chain", true); err != nil || prev {
		t.Fatalf("first engage: previous %v, %v; want false", prev, err)
	}
	engaged := read()
	var recent bool
	if err := admin.QueryRow(ctx(t), `SELECT $1::timestamptz > now() - interval '1 minute' AND $1::timestamptz <= clock_timestamp()`, engaged.epoch).Scan(&recent); err != nil || !recent {
		t.Fatalf("after the whole chain an engage left last_engaged_at %v (recent %v, %v); want the database's clock (0073's stamping)", engaged.epoch, recent, err)
	}

	before := mark()
	if prev, err := apply(t, ctl, "PRINCIPAL", "prn_chain", true); err != nil || !prev {
		t.Fatalf("repeat engage: previous %v, %v; want true", prev, err)
	}
	if after := read(); !same(after, before) {
		t.Fatalf("a repeat engage moved the row: %+v, want %+v (0074's guard)", after, before)
	}

	if _, err := apply(t, ctl, "PRINCIPAL", "prn_chain", false); err != nil {
		t.Fatal(err)
	}
	cleared := read()
	if !cleared.epoch.Equal(engaged.epoch) || cleared.engaged || cleared.by == "earlier_operator" {
		t.Fatalf("a clear: %+v; want last_engaged_at kept at %v, engaged false and the clearing login named", cleared, engaged.epoch)
	}

	before = mark()
	if prev, err := apply(t, ctl, "PRINCIPAL", "prn_chain", false); err != nil || prev {
		t.Fatalf("repeat clear: previous %v, %v; want false", prev, err)
	}
	if after := read(); !same(after, before) {
		t.Fatalf("a repeat clear moved the row: %+v, want %+v (0074's guard)", after, before)
	}
}
