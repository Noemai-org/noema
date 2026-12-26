package db_test

// EXE-12 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-12; A835, A866; SYNTHETIC), migration 0073: a scope remembers when it was last engaged, so that a clear does not bring back a grant that
// the engage voided, and Trust reads the scopes of its own tenant (read only) so that no new grant is issued into an engaged scope.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// REQ-EXE-008: a scope never engaged has the epoch (1970-01-01) as its last engage; an engage sets it from the database's clock; a repeat engage leaves it; a clear moves it to the end of the stop
// (0123: a grant issued while the scope was stopped stays dead); the next engage after a clear moves it again.
func TestAScopeRemembersItsLastEngageAcrossAClearAndARepeat(t *testing.T) {
	admin, ctl, _, _, _ := scopeWorld(t)
	read := func() time.Time {
		t.Helper()
		var at time.Time
		if err := admin.QueryRow(ctx(t), `SELECT last_engaged_at FROM kill_switch_scope WHERE tenant_id = 'ten_a' AND scope_kind = 'CAPABILITY' AND scope_key = 'sim.cap.x'`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	// a clear of a scope never seen creates the row and engages nothing
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.x", false); err != nil {
		t.Fatal(err)
	}
	if at := read(); !at.Equal(time.Unix(0, 0)) {
		t.Fatalf("a scope never engaged has last_engaged_at %v, want the epoch", at)
	}
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.x", true); err != nil {
		t.Fatal(err)
	}
	first := read()
	var recent bool
	if err := admin.QueryRow(ctx(t), `SELECT $1::timestamptz > now() - interval '1 minute' AND $1::timestamptz <= clock_timestamp()`, first).Scan(&recent); err != nil || !recent {
		t.Fatalf("an engage set last_engaged_at %v (recent %v, %v), want the database's clock", first, recent, err)
	}
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.x", true); err != nil { // a repeat engage
		t.Fatal(err)
	}
	if at := read(); !at.Equal(first) {
		t.Fatalf("a repeat engage moved last_engaged_at from %v to %v", first, at)
	}
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.x", false); err != nil { // a clear
		t.Fatal(err)
	}
	cleared := read()
	if !cleared.After(first) {
		t.Fatalf("a clear left last_engaged_at at %v (engaged %v): it must move to the end of the stop", cleared, first)
	}
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.x", false); err != nil { // a repeat clear
		t.Fatal(err)
	}
	if at := read(); !at.Equal(cleared) {
		t.Fatalf("a repeat clear moved last_engaged_at from %v to %v", cleared, at)
	}
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.x", true); err != nil { // the next engage
		t.Fatal(err)
	}
	if at := read(); !at.After(cleared) {
		t.Fatalf("a new engage left last_engaged_at at %v (was %v), want it to move", at, cleared)
	}
}

// INV-12, INV-11: Trust reads its own tenant's scopes and no other tenant's, and writes nothing.
func TestTrustReadsItsOwnTenantsScopesAndNeverWritesThem(t *testing.T) {
	admin, dsn := scopeDB(t)
	ctl, ctlB := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin"), testpg.EmitterLogin(t, admin, dsn, "ten_b", "admin")
	if _, err := apply(t, ctl, "PRINCIPAL", "prn_1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := apply(t, ctlB, "PRINCIPAL", "prn_b", true); err != nil {
		t.Fatal(err)
	}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")
	var keys []string
	rows, err := trust.Query(ctx(t), `SELECT scope_key FROM kill_switch_scope ORDER BY scope_key`)
	if err != nil {
		t.Fatalf("trust_rw reading the scopes: %v", err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	rows.Close()
	if len(keys) != 1 || keys[0] != "prn_1" {
		t.Fatalf("trust_rw of ten_a reads %v, want only its own tenant's scope [prn_1]", keys)
	}
	_, err = trust.Exec(ctx(t), `UPDATE kill_switch_scope SET engaged = false`)
	wantCode(t, err, denied, "trust_rw updating a scope")
	_, err = trust.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by) VALUES ('ten_a', 'PRINCIPAL', 'prn_9', true, 'x')`)
	wantCode(t, err, denied, "trust_rw inserting a scope")
	_, err = trust.Exec(ctx(t), `DELETE FROM kill_switch_scope`)
	wantCode(t, err, denied, "trust_rw deleting a scope")
}
