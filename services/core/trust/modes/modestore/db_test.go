package modestore_test

// TRU-21 (REQ-SEC-004, REQ-DATA-001; INV-12): what the database itself holds, whatever the Go code does. Forged versions, edits, deletes, a login that is not the control plane, and the other tenant.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func (w *world) seed(t *testing.T) {
	t.Helper()
	if _, err := w.store.Set(ctx(t), corr, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
}

// A version is exactly one more than the highest; a forged number is refused by the database even to the owner.
func TestTheDatabaseRefusesAForgedVersion(t *testing.T) {
	w := newWorld(t)
	w.seed(t)
	for _, v := range []int64{1, 3, 99} {
		_, err := w.admin.Exec(ctx(t), `INSERT INTO capability_mode_config (tenant_id, capability_id, segment, config_version, read_enabled, write_mode, changed_by, changed_at)
			VALUES ($1, $2, '', $3, true, 'GOVERNED', 'operator:op_forged', now())`, tenantA, capID, v)
		if err == nil {
			t.Errorf("version %d was inserted directly", v)
		}
	}
	// through the one function, a prior that is not the current version is a serialization failure, not a write
	tx, err := w.admins[tenantA].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx(t)) //nolint:errcheck // a refused call
	if _, err := tx.Exec(ctx(t), `SELECT capability_mode_apply_t($1, '', 7, true, 'GOVERNED', NULL, NULL, 'operator:op_forged', now())`, capID); err == nil {
		t.Error("a forged prior version was accepted")
	}
	if got := w.rows(tenantA, capID); len(got) != 1 {
		t.Errorf("%+v", got)
	}
}

// A version is never edited, deleted or truncated, by any role (insert-only, like the Record).
func TestAVersionIsNeverEditedOrDeleted(t *testing.T) {
	w := newWorld(t)
	w.seed(t)
	for _, stmt := range []string{
		`UPDATE capability_mode_config SET write_mode = 'OFF'`,
		`UPDATE capability_mode_config SET config_version = 5`,
		`DELETE FROM capability_mode_config`,
		`TRUNCATE capability_mode_config`,
	} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted", stmt)
		}
	}
	if got := w.rows(tenantA, capID); len(got) != 1 || got[0].Write != "ASSISTED" {
		t.Errorf("%+v", got)
	}
}

// Per-power roles: no runtime login inserts directly, and the writing function answers only a tenant's admin emitter login.
func TestOnlyTheAdminEmitterLoginWrites(t *testing.T) {
	w := newWorld(t)
	insert := `INSERT INTO capability_mode_config (tenant_id, capability_id, segment, config_version, read_enabled, write_mode, changed_by, changed_at) VALUES ('ten_aa', 'tst.cap.example_write', '', 1, true, 'GOVERNED', 'operator:op_x', now())`
	if _, err := w.trust[tenantA].Exec(ctx(t), insert); err == nil {
		t.Error("the trust login inserted")
	}
	if _, err := w.exec[tenantA].Exec(ctx(t), insert); err == nil {
		t.Error("the execution login inserted")
	}
	call := `SELECT capability_mode_apply_t('tst.cap.example_write', '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_x', now())`
	if _, err := w.trust[tenantA].Exec(ctx(t), call); err == nil {
		t.Error("the trust login called the writing function")
	}
	if _, err := w.exec[tenantA].Exec(ctx(t), call); err == nil {
		t.Error("the execution login called the writing function")
	}
	if len(w.rows(tenantA, capID)) != 0 {
		t.Error("a row exists")
	}
}

// The admin login of one tenant can only write its own tenant: the function takes the tenant from the login.
func TestAnAdminLoginWritesOnlyItsOwnTenant(t *testing.T) {
	w := newWorld(t)
	tx, err := w.admins[tenantA].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	var v int64
	if err := tx.QueryRow(ctx(t), `SELECT capability_mode_apply_t($1, '', 0, true, 'SHADOW', NULL, NULL, 'operator:op_x', now())`, capID).Scan(&v); err != nil || v != 1 {
		t.Fatalf("%v %d", err, v)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if len(w.rows(tenantA, capID)) != 1 || len(w.rows(tenantB, capID)) != 0 {
		t.Errorf("A has %d rows and B has %d: the admin login of A wrote another tenant's setting", len(w.rows(tenantA, capID)), len(w.rows(tenantB, capID)))
	}
}

// The shape is held by the database as well: a write mode needs reads, a window that ends before it starts, a segment and a bad author are refused.
func TestTheDatabaseHoldsTheShape(t *testing.T) {
	w := newWorld(t)
	bad := map[string]string{
		"shadow without reads": `SELECT capability_mode_apply_t('tst.cap.example_write', '', 0, false, 'SHADOW', NULL, NULL, 'operator:op_x', now())`,
		"unknown write mode":   `SELECT capability_mode_apply_t('tst.cap.example_write', '', 0, true, 'AUTO', NULL, NULL, 'operator:op_x', now())`,
		"inverted window":      `SELECT capability_mode_apply_t('tst.cap.example_write', '', 0, true, 'SHADOW', now(), now() - interval '1 hour', 'operator:op_x', now())`,
		"a segment":            `SELECT capability_mode_apply_t('tst.cap.example_write', 'retail', 0, true, 'SHADOW', NULL, NULL, 'operator:op_x', now())`,
		"author not operator":  `SELECT capability_mode_apply_t('tst.cap.example_write', '', 0, true, 'SHADOW', NULL, NULL, 'admin:op_x', now())`,
		"bad capability":       `SELECT capability_mode_apply_t('Example Write', '', 0, true, 'SHADOW', NULL, NULL, 'operator:op_x', now())`,
		"no time":              `SELECT capability_mode_apply_t('tst.cap.example_write', '', 0, true, 'SHADOW', NULL, NULL, 'operator:op_x', NULL)`,
	}
	for name, q := range bad {
		tx, err := w.admins[tenantA].Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx(t), q); err == nil {
			t.Errorf("%s was accepted", name)
		}
		_ = tx.Rollback(ctx(t))
	}
}
