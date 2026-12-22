package db_test

// EXE-12 slice 1, migrations 0055 and 0073 (0073 replaces the apply function so a repeat changes nothing, A1707): the scoped emergency brake, database half (REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12; A829, A835, A837, committed in DEC-2026-12-02-architect-rulings-a826-a831 and DEC-2026-12-03-architect-rulings-a835-a842). The tenant switch of migration 0042
// stays; the brake adds scopes narrower than the tenant: one capability or one principal (A866). The tenant's admin emitter login engages and clears a scope through
// kill_switch_scope_apply_t, which takes the tenant from the login and returns the previous state; Execution reads the scopes of its own tenant. Synthetic tenants.

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func scopeDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	return admin, dsn
}

func scopeWorld(t *testing.T) (admin *pgxpool.Pool, ctl, ctlB, exec, execB *pgxpool.Pool) {
	t.Helper()
	admin, dsn := scopeDB(t)
	return admin, testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin"), testpg.EmitterLogin(t, admin, dsn, "ten_b", "admin"),
		testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a"), testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_b")
}

func apply(t *testing.T, pool *pgxpool.Pool, kind, key string, on bool) (prev bool, err error) {
	t.Helper()
	err = pool.QueryRow(ctx(t), `SELECT kill_switch_scope_apply_t($1, $2, $3)`, kind, key, on).Scan(&prev)
	return
}

// REQ-EXE-008: the admin login engages and clears a scope of its own tenant and learns the previous state; engaging an engaged scope and clearing a clear one are allowed.
func TestTheAdminLoginEngagesAndClearsAScopeAndLearnsThePreviousState(t *testing.T) {
	admin, ctl, _, exec, _ := scopeWorld(t)
	for _, c := range []struct{ kind, key string }{{"CAPABILITY", "sim.cap.refund_correction"}, {"PRINCIPAL", "prn_1"}} {
		if prev, err := apply(t, ctl, c.kind, c.key, true); err != nil || prev {
			t.Fatalf("%s engage: previous %v, %v; want false", c.kind, prev, err)
		}
		if prev, err := apply(t, ctl, c.kind, c.key, true); err != nil || !prev {
			t.Fatalf("%s engage again: previous %v, %v; want true", c.kind, prev, err)
		}
		var engaged bool
		if err := exec.QueryRow(ctx(t), `SELECT engaged FROM kill_switch_scope WHERE scope_kind = $1 AND scope_key = $2`, c.kind, c.key).Scan(&engaged); err != nil || !engaged {
			t.Fatalf("%s read by Execution: engaged %v, %v", c.kind, engaged, err)
		}
		var by string
		if err := admin.QueryRow(ctx(t), `SELECT changed_by FROM kill_switch_scope WHERE scope_kind = $1 AND scope_key = $2`, c.kind, c.key).Scan(&by); err != nil || !strings.HasPrefix(by, "record_emitter__ten_a_") {
			t.Fatalf("%s changed_by %q, %v; want the admin login that engaged it", c.kind, by, err)
		}
		if prev, err := apply(t, ctl, c.kind, c.key, false); err != nil || !prev {
			t.Fatalf("%s clear: previous %v, %v; want true", c.kind, prev, err)
		}
		if prev, err := apply(t, ctl, c.kind, c.key, false); err != nil || prev {
			t.Fatalf("%s clear again: previous %v, %v; want false", c.kind, prev, err)
		}
		if err := exec.QueryRow(ctx(t), `SELECT engaged FROM kill_switch_scope WHERE scope_kind = $1 AND scope_key = $2`, c.kind, c.key).Scan(&engaged); err != nil || engaged {
			t.Fatalf("%s read after the clear: engaged %v, %v", c.kind, engaged, err)
		}
	}
}

// INV-11, INV-12: every other login is refused by the function itself; the admin login has no direct privilege on the table; Execution reads and never writes.
func TestOnlyTheAdminLoginAppliesAScopeAndNobodyWritesTheTableDirectly(t *testing.T) {
	admin, dsn := scopeDB(t)
	ctl := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	exec := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.x", true); err != nil {
		t.Fatal(err)
	}
	if _, err := apply(t, exec, "CAPABILITY", "sim.cap.y", true); err == nil {
		t.Fatal("Execution engaged a scope")
	} else {
		wantCode(t, err, denied, "execution_rw applying a scope")
	}
	// an emitter login that is not the admin login holds the same EXECUTE right and is refused inside the function, not by a missing tenant
	edge := testpg.EmitterLogin(t, admin, dsn, "ten_a", "core-edge")
	if _, err := apply(t, edge, "CAPABILITY", "sim.cap.z", true); err == nil {
		t.Fatal("a non-admin emitter login engaged a scope")
	} else {
		wantCode(t, err, denied, "a non-admin emitter login applying a scope")
	}
	_, err := exec.Exec(ctx(t), `UPDATE kill_switch_scope SET engaged = false`)
	wantCode(t, err, denied, "execution_rw updating the table")
	_, err = exec.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged) VALUES ('ten_a', 'PRINCIPAL', 'prn_9', true)`)
	wantCode(t, err, denied, "execution_rw inserting")
	_, err = ctl.Exec(ctx(t), `UPDATE kill_switch_scope SET engaged = false`)
	wantCode(t, err, denied, "the admin login updating the table directly")
	var n int
	wantCode(t, ctl.QueryRow(ctx(t), `SELECT count(*) FROM kill_switch_scope`).Scan(&n), denied, "the admin login reading the table directly")
	var engaged bool
	if err := admin.QueryRow(ctx(t), `SELECT engaged FROM kill_switch_scope WHERE scope_key = 'sim.cap.x'`).Scan(&engaged); err != nil || !engaged {
		t.Fatalf("engaged %v, %v: a refused statement must change nothing", engaged, err)
	}
}

// INV-12: the tenant is the login's. Another tenant's login engages its own scope and neither sees nor changes this tenant's.
func TestScopesAreTheirTenantsOwn(t *testing.T) {
	_, ctl, ctlB, exec, execB := scopeWorld(t)
	if _, err := apply(t, ctl, "PRINCIPAL", "prn_1", true); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := execB.QueryRow(ctx(t), `SELECT count(*) FROM kill_switch_scope`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("ten_b's Execution reads %d of ten_a's scopes, %v", n, err)
	}
	if prev, err := apply(t, ctlB, "PRINCIPAL", "prn_1", true); err != nil || prev {
		t.Fatalf("ten_b engages the same key: previous %v, %v; want false (its own row)", prev, err)
	}
	if prev, err := apply(t, ctlB, "PRINCIPAL", "prn_1", false); err != nil || !prev {
		t.Fatalf("ten_b clears: previous %v, %v", prev, err)
	}
	var engaged bool
	if err := exec.QueryRow(ctx(t), `SELECT engaged FROM kill_switch_scope WHERE scope_key = 'prn_1'`).Scan(&engaged); err != nil || !engaged {
		t.Fatalf("ten_a's scope after ten_b's clear: engaged %v, %v", engaged, err)
	}
}

// A835, A837: a scope clears alone. Clearing a scope never clears a wider one, and the tenant switch and the scopes are independent: each (kind, key) is its own row.
func TestAScopeClearsAloneAndTheTenantSwitchIsIndependent(t *testing.T) {
	admin, ctl, _, exec, _ := scopeWorld(t)
	if _, err := ctl.Exec(ctx(t), `SELECT kill_switch_apply_t(true)`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ kind, key string }{{"CAPABILITY", "sim.cap.a"}, {"CAPABILITY", "sim.cap.b"}, {"PRINCIPAL", "sim.cap.a"}} {
		if _, err := apply(t, ctl, c.kind, c.key, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := apply(t, ctl, "CAPABILITY", "sim.cap.a", false); err != nil {
		t.Fatal(err)
	}
	var on bool
	if err := admin.QueryRow(ctx(t), `SELECT kill_switch FROM tenant WHERE tenant_id = 'ten_a'`).Scan(&on); err != nil || !on {
		t.Fatalf("the tenant switch is %v, %v after a scope clear; want still on", on, err)
	}
	rows, err := exec.Query(ctx(t), `SELECT scope_kind || ':' || scope_key FROM kill_switch_scope WHERE engaged ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if strings.Join(got, ",") != "CAPABILITY:sim.cap.b,PRINCIPAL:sim.cap.a" {
		t.Fatalf("engaged scopes %v", got)
	}
}

// INV-12: the kind is CAPABILITY or PRINCIPAL (TENANT has its own route, and the POC has no AGENT scope, A866) and the key has the shape of an identifier: anything else is refused and writes nothing.
func TestTheKindIsClosedAndTheKeyIsAnIdentifier(t *testing.T) {
	admin, ctl, _, _, _ := scopeWorld(t)
	for _, c := range []struct{ kind, key string }{
		{"TENANT", "ten_a"}, {"AGENT", "agt_1"}, {"capability", "sim.cap.a"}, {"", "x"}, {"ROLE", "approver"},
		{"CAPABILITY", ""}, {"CAPABILITY", "a b"}, {"CAPABILITY", "a/b"}, {"CAPABILITY", "a'b"}, {"PRINCIPAL", strings.Repeat("a", 129)}, {"PRINCIPAL", "prn_1\n"},
	} {
		if _, err := apply(t, ctl, c.kind, c.key, true); err == nil {
			t.Errorf("%q %q was accepted", c.kind, c.key)
		}
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM kill_switch_scope`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows after the refusals, %v", n, err)
	}
}

// REQ-AUD-001: a scope row is never deleted or truncated by any role, and only the state, the changer and the time of change may move: never its tenant, kind or key.
func TestAScopeRowIsNeverDeletedAndItsKeyNeverMoves(t *testing.T) {
	admin, ctl, _, _, _ := scopeWorld(t)
	if _, err := apply(t, ctl, "PRINCIPAL", "prn_1", true); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{`DELETE FROM kill_switch_scope`, `TRUNCATE kill_switch_scope`, `UPDATE kill_switch_scope SET scope_key = 'prn_2'`,
		`UPDATE kill_switch_scope SET scope_kind = 'CAPABILITY'`, `UPDATE kill_switch_scope SET tenant_id = 'ten_b'`} {
		if _, err := admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was allowed", stmt)
		}
	}
	var enabled, forced bool
	if err := admin.QueryRow(ctx(t), `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'public.kill_switch_scope'::regclass`).Scan(&enabled, &forced); err != nil || !enabled || !forced {
		t.Fatalf("row security enabled=%v forced=%v: %v", enabled, forced, err)
	}
}

// INV-11 (one switch, one answer): a second change waits for the first and reads the state the first left, so the previous state it learns is never stale. The first clear is held open in
// a transaction; the second engage starts meanwhile and must answer "was clear" (the first's result), not "was engaged" (the state before the first).
func TestASecondChangeReadsTheStateTheFirstLeft(t *testing.T) {
	_, ctl, _, _, _ := scopeWorld(t)
	if _, err := apply(t, ctl, "PRINCIPAL", "prn_race", true); err != nil {
		t.Fatal(err)
	}
	tx, err := ctl.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx(t)) //nolint:errcheck // rollback after commit is a no-op
	var first bool
	if err := tx.QueryRow(ctx(t), `SELECT kill_switch_scope_apply_t('PRINCIPAL', 'prn_race', false)`).Scan(&first); err != nil || !first {
		t.Fatalf("first clear: previous %v, %v; want true", first, err)
	}
	type answer struct {
		prev bool
		err  error
	}
	done := make(chan answer, 1)
	go func() {
		prev, err := apply(t, ctl, "PRINCIPAL", "prn_race", true)
		done <- answer{prev, err}
	}()
	select {
	case a := <-done:
		t.Fatalf("the second change answered (%v, %v) while the first was still open", a.prev, a.err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if a := <-done; a.err != nil || a.prev {
		t.Fatalf("second engage: previous %v, %v; want false (the state the first clear left)", a.prev, a.err)
	}
}

// REQ-EXE-008, INV-03 (SR finding on 0055, A866): a repeat that changes no state leaves the row's attribution alone. A repeat engage or a repeat clear returns the state it found, and
// `changed_by` and `changed_at` stay what the last real change set, so the row never names an operator who changed nothing (the Record holds no event for an idempotent repeat). The
// row is marked by the superuser to read as another operator's change, as a second admin login of the same tenant would have left it.
func TestARepeatThatChangesNothingLeavesTheAttributionAlone(t *testing.T) {
	admin, ctl, _, _, _ := scopeWorld(t)
	for _, state := range []bool{true, false} {
		if _, err := apply(t, ctl, "PRINCIPAL", "prn_repeat", true); err != nil {
			t.Fatal(err)
		}
		if !state {
			if _, err := apply(t, ctl, "PRINCIPAL", "prn_repeat", false); err != nil {
				t.Fatal(err)
			}
		}
		const mark = "earlier_operator"
		var markedAt time.Time
		if err := admin.QueryRow(ctx(t), `UPDATE kill_switch_scope SET changed_by = $1, changed_at = now() - interval '1 hour' WHERE scope_kind = 'PRINCIPAL' AND scope_key = 'prn_repeat' RETURNING changed_at`, mark).Scan(&markedAt); err != nil {
			t.Fatal(err)
		}
		if prev, err := apply(t, ctl, "PRINCIPAL", "prn_repeat", state); err != nil || prev != state {
			t.Fatalf("repeat of engaged=%v: previous %v, %v; want %v", state, prev, err, state)
		}
		var by string
		var at time.Time
		var engaged bool
		if err := admin.QueryRow(ctx(t), `SELECT changed_by, changed_at, engaged FROM kill_switch_scope WHERE scope_kind = 'PRINCIPAL' AND scope_key = 'prn_repeat'`).Scan(&by, &at, &engaged); err != nil {
			t.Fatal(err)
		}
		if by != mark || !at.Equal(markedAt) || engaged != state {
			t.Fatalf("repeat of engaged=%v moved the row: changed_by %q (want %q), changed_at %v (want %v), engaged %v", state, by, mark, at, markedAt, engaged)
		}
	}
}

// REQ-EXE-008, INV-12 (A1707): migration 0073 replaces kill_switch_scope_apply_t and keeps what 0055 gave it. The function is still SECURITY DEFINER with the fixed search_path, owned by
// record_append, and executable by record_emitter alone (no PUBLIC); a replacement that dropped SECURITY DEFINER would run as the caller, who holds no privilege on the table.
func TestTheReplacedApplyFunctionKeepsItsOwnerDefinerAndGrants(t *testing.T) {
	admin, _ := scopeDB(t)
	var owner, config string
	var definer, emitter, exec bool
	if err := admin.QueryRow(ctx(t), `SELECT pg_get_userbyid(p.proowner), p.prosecdef, coalesce(array_to_string(p.proconfig, ','), ''),
		has_function_privilege('record_emitter', p.oid, 'EXECUTE'), has_function_privilege('execution_rw', p.oid, 'EXECUTE')
		FROM pg_proc p WHERE p.oid = 'public.kill_switch_scope_apply_t(text, text, boolean)'::regprocedure`).Scan(&owner, &definer, &config, &emitter, &exec); err != nil {
		t.Fatal(err)
	}
	if owner != "record_append" || !definer || config != "search_path=pg_catalog, pg_temp" || !emitter || exec {
		t.Fatalf("apply function: owner %q definer %v config %q record_emitter %v execution_rw %v; want record_append, true, search_path=pg_catalog, pg_temp, true, false", owner, definer, config, emitter, exec)
	}
	var publicGrant bool
	if err := admin.QueryRow(ctx(t), `SELECT EXISTS (SELECT 1 FROM pg_proc p, aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
		WHERE p.oid = 'public.kill_switch_scope_apply_t(text, text, boolean)'::regprocedure AND a.grantee = 0 AND a.privilege_type = 'EXECUTE')`).Scan(&publicGrant); err != nil {
		t.Fatal(err)
	}
	if publicGrant {
		t.Fatal("apply function: PUBLIC holds EXECUTE")
	}
}
