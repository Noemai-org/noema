package db_test

import (
	"testing"
)

// EXE-15 (REQ-EXE-010, REQ-OPS-006; INV-33, INV-34, REQ-SEC-004; A865 migration 0050; SYNTHETIC): a signed connector qualification record is stored insert-only, one row per
// (tenant, connector, command, qualified_at), and Execution and Trust may read it; nothing else is writable by a power login.

const qualRow = `INSERT INTO connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, json)
 VALUES ('ten_a', 'x.conn', 'x.cmd', $1, '2026-12-01T00:00:00Z', '2026-12-31T00:00:00Z', '{"connector_id":"x.conn","command":"x.cmd"}'::jsonb)`

func TestAQualificationRecordIsStoredWithItsTierAndWindow(t *testing.T) { // REQ-EXE-010
	pool := migrated(t)
	if _, err := pool.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), qualRow, "A"); err != nil {
		t.Fatalf("a tier A record was refused: %v", err)
	}
}

func TestATierOutsideAToCIsRefused(t *testing.T) { // INV-33: there is no tier D
	pool := migrated(t)
	if _, err := pool.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), qualRow, "D"); err == nil {
		t.Fatal("tier D was stored")
	}
}

func TestAQualificationRecordIsNeverEditedOrDeleted(t *testing.T) { // INV-34: a new qualification is a new row
	pool := migrated(t)
	if _, err := pool.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), qualRow, "B"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `UPDATE connector_qualification SET tier = 'A'`); err == nil {
		t.Error("a qualification was updated")
	}
	if _, err := pool.Exec(ctx(t), `DELETE FROM connector_qualification`); err == nil {
		t.Error("a qualification was deleted")
	}
}

func TestAWindowThatEndsBeforeItStartsIsRefused(t *testing.T) { // REQ-OPS-006
	pool := migrated(t)
	if _, err := pool.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `INSERT INTO connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, json)
 VALUES ('ten_a', 'x.conn', 'x.cmd', 'A', '2026-12-31T00:00:00Z', '2026-12-01T00:00:00Z', '{}'::jsonb)`); err == nil {
		t.Fatal("a window that ends before it starts was stored")
	}
}

func TestNoPowerLoginWritesAQualification(t *testing.T) { // REQ-SEC-004: the records are loaded by the migrating role, not by a power
	pool := migrated(t)
	for _, role := range []string{"execution_rw", "trust_rw"} {
		if err := try(t, pool, role, `SELECT 1 FROM connector_qualification`); err != nil {
			t.Errorf("%s cannot read: %v", role, err)
		}
	}
	for _, role := range []string{"execution_rw", "trust_rw", "orchestrator_rw", "outcome_rw", "evidence_rw"} {
		wantCode(t, try(t, pool, role, `DELETE FROM connector_qualification`), denied, role+" deleting a qualification")
		wantCode(t, try(t, pool, role, qualRow, "A"), denied, role+" inserting a qualification")
	}
}
