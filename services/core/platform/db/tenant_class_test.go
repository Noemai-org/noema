package db_test

// TRU-25 (A1836; REQ-TRU-017, REQ-SEC-004; INV-12): what docs/runbooks/tenant-class.md says about migration 0204 is tested here, in the deployment's shape (the non-superuser migration login, A920): the
// class is written once, by the migrating role, through tenant_class_set; no runtime login can write or change it; no row reads as REAL. All data is SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func (w *packCountWorld) classOf(t *testing.T, p *pgxpool.Pool) (string, error) {
	t.Helper()
	var c string
	err := p.QueryRow(ctx(t), `SELECT capability_mode_tenant_class_t()`).Scan(&c)
	return c, err
}

// A tenant with no row is REAL; a class is set once by the migrating login, recorded with who set it; a second set for the same tenant fails on the key whatever the value; each tenant reads its own.
func TestATenantClassIsSetOnceByTheMigratingRole(t *testing.T) {
	w := newPackCountWorld(t)
	if c, err := w.classOf(t, w.adminA); err != nil || c != "REAL" {
		t.Fatalf("no row: %q %v, want REAL", c, err)
	}
	if _, err := w.mig.Exec(ctx(t), `SELECT tenant_class_set('ten_a', 'SYNTHETIC')`); err != nil {
		t.Fatal(err)
	}
	var by string
	if err := w.admin.QueryRow(ctx(t), `SELECT set_by FROM tenant_class WHERE tenant_id = 'ten_a'`).Scan(&by); err != nil || by != w.ownerNm {
		t.Errorf("set_by %q (%v), want the migrating login %q", by, err, w.ownerNm)
	}
	if c, err := w.classOf(t, w.adminA); err != nil || c != "SYNTHETIC" {
		t.Errorf("tenant A reads %q %v, want SYNTHETIC", c, err)
	}
	if c, err := w.classOf(t, w.adminB); err != nil || c != "REAL" {
		t.Errorf("tenant B reads %q %v while only A was set, want REAL", c, err)
	}
	for _, class := range []string{"REAL", "SYNTHETIC"} {
		if _, err := w.mig.Exec(ctx(t), `SELECT tenant_class_set('ten_a', $1)`, class); err == nil {
			t.Errorf("a second tenant_class_set(%s) for the same tenant was accepted", class)
		}
	}
	if _, err := w.mig.Exec(ctx(t), `SELECT tenant_class_set('ten_b', 'NEITHER')`); err == nil {
		t.Error("a class that is neither REAL nor SYNTHETIC was accepted")
	}
	for _, stmt := range []string{`UPDATE tenant_class SET class = 'REAL'`, `DELETE FROM tenant_class`, `TRUNCATE tenant_class`} {
		if _, err := w.mig.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted for the migrating login", stmt)
		}
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted for the superuser", stmt)
		}
	}
	if c, err := w.classOf(t, w.adminA); err != nil || c != "SYNTHETIC" {
		t.Errorf("tenant A reads %q %v after the refused changes, want SYNTHETIC", c, err)
	}
}

// No runtime login (a power, the control plane's admin login, another emitter, record_append) can call tenant_class_set or touch the table, so no application or tenant login can correct a class.
func TestNoRuntimeLoginCanSetOrChangeATenantClass(t *testing.T) {
	w := newPackCountWorld(t)
	logins := map[string]*pgxpool.Pool{
		"trust": testpg.TenantLogin(t, w.admin, w.dsn, "trust_rw", "ten_a"), "execution": testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", "ten_a"),
		"outcome": testpg.TenantLogin(t, w.admin, w.dsn, "outcome_rw", "ten_a"), "admin": w.adminA, "edge": testpg.EmitterLogin(t, w.admin, w.dsn, "ten_a", "core-edge"),
	}
	for name, p := range logins {
		if _, err := p.Exec(ctx(t), `SELECT tenant_class_set('ten_a', 'SYNTHETIC')`); err == nil || !strings.Contains(err.Error(), "SQLSTATE 42501") {
			t.Errorf("%s login called tenant_class_set: %v, want 42501", name, err)
		}
		for _, stmt := range []string{`INSERT INTO tenant_class (tenant_id, class, set_by) VALUES ('ten_a', 'SYNTHETIC', 'x')`, `UPDATE tenant_class SET class = 'REAL'`, `DELETE FROM tenant_class`, `SELECT 1 FROM tenant_class`} {
			if _, err := p.Exec(ctx(t), stmt); err == nil {
				t.Errorf("%s login ran %s", name, stmt)
			}
		}
	}
	assertFunctionACL(t, w.cfWorld, "public.tenant_class_set(text, text)")
	assertFunctionACL(t, w.cfWorld, "public.capability_mode_tenant_class_t()", "record_emitter", "record_append")
	assertTableACL(t, w.cfWorld, "tenant_class", map[string][]string{"record_append": {"SELECT"}})
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM tenant_class`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows after the refused writes (%v)", n, err)
	}
}
