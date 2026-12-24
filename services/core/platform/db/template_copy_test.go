package db_test

// TST-FLK-02 (provisional ID; A1445): the database tests were timing out. One package ran about 370 tests, and about 115 of them each created a database, installed pgsodium behind
// a server-wide lock, and ran every migration again (REQ-TST-001, REQ-TST-004: a real server, no fakes). The helper `migrated` now copies one database that was migrated once per
// test binary. These cases pin the two properties that the copy must keep: one migration run, and databases that do not share rows. Every database here is SYNTHETIC.

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func appliedAt(t *testing.T, dsn string) string {
	t.Helper()
	pool, err := pgxpool.New(ctx(t), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var at string
	if err := pool.QueryRow(ctx(t), `SELECT applied_at::text FROM schema_migration ORDER BY name LIMIT 1`).Scan(&at); err != nil {
		t.Fatalf("read schema_migration: %v", err)
	}
	return at
}

func TestMigratedTestDatabasesShareOneMigrationRun(t *testing.T) {
	_, a := migratedDSN(t)
	_, b := migratedDSN(t)
	if appliedAt(t, a) != appliedAt(t, b) {
		t.Fatalf("two test databases were migrated separately: the migrations ran twice in one test binary")
	}
}

func TestMigratedTestDatabasesDoNotShareRows(t *testing.T) {
	a := migrated(t)
	b := migrated(t)
	if _, err := a.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_copy', 'only in a')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var n int
	if err := b.QueryRow(ctx(t), `SELECT count(*) FROM tenant WHERE tenant_id = 'ten_copy'`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("a row written to one test database is visible in another: %d", n)
	}
}
