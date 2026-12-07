package db_test

// EXE-13, the tripwire engage path (A1002, interim): a tripwire acts as core-execution, with the execution key ring and the execution login of its tenant. The login may ENGAGE a
// scope of its own tenant through kill_switch_scope_engage_t and nothing else: the function has no "off" argument, no other power's login may call it, and no login writes the table
// directly. Clearing stays the admin login's (migration 0055). REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12; A835, A866. Synthetic tenants.

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func engage(t *testing.T, pool *pgxpool.Pool, kind, key string) (prev bool, err error) {
	t.Helper()
	err = pool.QueryRow(ctx(t), `SELECT kill_switch_scope_engage_t($1, $2)`, kind, key).Scan(&prev)
	return
}

// REQ-EXE-008: the execution login engages a scope of its own tenant, learns the previous state, and the row names that login.
func TestTheExecutionLoginEngagesAScopeOfItsOwnTenantAndLearnsThePreviousState(t *testing.T) {
	admin, _, _, exec, _ := scopeWorld(t)
	for _, c := range []struct{ kind, key string }{{"CAPABILITY", "fin.cap.refund_correction"}, {"PRINCIPAL", "prn_1"}} {
		if prev, err := engage(t, exec, c.kind, c.key); err != nil || prev {
			t.Fatalf("%s engage: previous %v, %v; want false", c.kind, prev, err)
		}
		if prev, err := engage(t, exec, c.kind, c.key); err != nil || !prev {
			t.Fatalf("%s engage again: previous %v, %v; want true", c.kind, prev, err)
		}
		var engaged bool
		var by string
		if err := admin.QueryRow(ctx(t), `SELECT engaged, changed_by FROM kill_switch_scope WHERE tenant_id = 'ten_a' AND scope_kind = $1 AND scope_key = $2`, c.kind, c.key).Scan(&engaged, &by); err != nil || !engaged {
			t.Fatalf("%s: engaged %v, %v", c.kind, engaged, err)
		}
		if !strings.HasPrefix(by, "execution_rw__ten_a_") {
			t.Errorf("%s changed_by %q; want the execution login that engaged it", c.kind, by)
		}
	}
}

// INV-03: the engage path cannot clear. A scope the admin cleared stays clear until engaged again, and the execution login cannot clear it by any call.
func TestTheEngagePathNeverClearsAScope(t *testing.T) {
	admin, ctl, _, exec, _ := scopeWorld(t)
	if _, err := apply(t, ctl, "CAPABILITY", "fin.cap.x", true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if prev, err := engage(t, exec, "CAPABILITY", "fin.cap.x"); err != nil || !prev {
			t.Fatalf("engage %d of an engaged scope: previous %v, %v; want true", i, prev, err)
		}
	}
	if _, err := apply(t, exec, "CAPABILITY", "fin.cap.x", false); err == nil {
		t.Fatal("the execution login cleared through the admin function")
	}
	if _, err := exec.Exec(ctx(t), `UPDATE kill_switch_scope SET engaged = false`); err == nil {
		t.Fatal("the execution login updated the table directly")
	}
	if _, err := exec.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by, changed_at) VALUES ('ten_a','CAPABILITY','fin.cap.y',true,'x',now())`); err == nil {
		t.Fatal("the execution login inserted directly")
	}
	var engaged bool
	if err := admin.QueryRow(ctx(t), `SELECT engaged FROM kill_switch_scope WHERE scope_key = 'fin.cap.x'`).Scan(&engaged); err != nil || !engaged {
		t.Fatalf("engaged %v, %v; want still engaged", engaged, err)
	}
}

// INV-11: no other login calls the engage function: not another power's, not the admin emitter, not the migrating role's tenant-less session.
func TestNoLoginButExecutionCallsTheEngageFunction(t *testing.T) {
	admin, dsn := scopeDB(t)
	for name, pool := range map[string]*pgxpool.Pool{
		"trust":   testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a"),
		"outcome": testpg.TenantLogin(t, admin, dsn, "outcome_rw", "ten_a"),
		"admin":   testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin"),
	} {
		if _, err := engage(t, pool, "CAPABILITY", "fin.cap.z"); err == nil {
			t.Errorf("the %s login engaged a scope through the execution function", name)
		}
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM kill_switch_scope`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows after the refusals, %v", n, err)
	}
}

// INV-12: the tenant is the login's own, and the kind and key shapes of migration 0055 hold: another tenant's login neither sees nor moves this tenant's row, and a bad kind or key writes nothing.
func TestTheEngageFunctionKeepsTheTenantAndTheShapesOfTheScopeTable(t *testing.T) {
	admin, _, _, exec, execB := scopeWorld(t)
	if _, err := engage(t, exec, "PRINCIPAL", "prn_1"); err != nil {
		t.Fatal(err)
	}
	if prev, err := engage(t, execB, "PRINCIPAL", "prn_1"); err != nil || prev {
		t.Fatalf("ten_b engages the same key: previous %v, %v; want false (its own row)", prev, err)
	}
	var n int
	if err := execB.QueryRow(ctx(t), `SELECT count(*) FROM kill_switch_scope`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("ten_b's Execution reads %d scopes, %v; want its own one", n, err)
	}
	for _, c := range []struct{ kind, key string }{{"TENANT", "ten_a"}, {"AGENT", "agt_1"}, {"capability", "fin.cap.a"}, {"", "x"}, {"CAPABILITY", ""}, {"CAPABILITY", "a b"}, {"PRINCIPAL", strings.Repeat("a", 129)}} {
		if _, err := engage(t, exec, c.kind, c.key); err == nil {
			t.Errorf("%q %q was accepted", c.kind, c.key)
		}
	}
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM kill_switch_scope`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("%d rows; want exactly the two engaged ones, %v", n, err)
	}
}
