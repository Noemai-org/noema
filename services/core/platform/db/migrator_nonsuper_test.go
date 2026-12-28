package db_test

// A920 (Architect, 6 Dec 2026), REQ-SEC-004, REQ-AUD-001: every migration applies, and every provisioning function works, as the migration login the deployment uses. deploy/compose/postgres/init.sh
// creates noema_migration_login as LOGIN NOSUPERUSER and a member of noema_migrator, the owner of the database; the harness of the other tests migrates as the cluster's superuser, which row-level
// security does not bind, so a statement that only a superuser can run passed every test and failed in the deployment (0052 and 0054). All data is SYNTHETIC.

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

// nonSuperMigrated makes an empty database, owned by noema_migrator as in init.sh, and migrates it through a login that is a member of noema_migrator and nothing more (no superuser, no
// CREATEROLE, no CREATEDB, no BYPASSRLS). It returns the superuser pool (for seeding what only the operator's superuser may write, such as a tenant row) and the migration login's pool.
func nonSuperMigrated(t *testing.T) (admin, mig *pgxpool.Pool, dsn string) {
	t.Helper()
	admin, mig, dsn = nonSuperLogin(t)
	c, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := db.Migrate(c, mig, migrations.FS); err != nil {
		t.Fatalf("migrate as the non-superuser migration login: %v", err)
	}
	return admin, mig, dsn
}

// nonSuperLogin makes the same empty database and the same login as nonSuperMigrated, and applies nothing.
func nonSuperLogin(t *testing.T) (admin, mig *pgxpool.Pool, dsn string) {
	t.Helper()
	admin, dsn = testpg.NewDatabase(t)
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	login := "nsmig_" + dbName
	for _, stmt := range []string{
		`CREATE ROLE ` + pgx.Identifier{login}.Sanitize() + ` LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS IN ROLE noema_migrator`,
		`ALTER DATABASE ` + pgx.Identifier{dbName}.Sanitize() + ` OWNER TO noema_migrator`,
		`GRANT CREATE ON SCHEMA public TO noema_migrator`,
		`GRANT record_append TO noema_migrator WITH ADMIN OPTION`, // init.sh: migration 0001 hands tables and functions to record_append
	} {
		if _, err := admin.Exec(ctx(t), stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	t.Cleanup(func() {
		// drop what the login owns (the migrations ran as it), then the role
		c := ctx(t)
		_, _ = admin.Exec(c, `DROP OWNED BY `+pgx.Identifier{login}.Sanitize())
		_, _ = admin.Exec(c, `DROP ROLE IF EXISTS `+pgx.Identifier{login}.Sanitize())
	})
	u.User = url.User(login)
	mig, err = pgxpool.New(ctx(t), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mig.Close)
	return admin, mig, dsn
}

// REQ-SEC-004 (A920): the migration login is not a superuser, and every migration file is applied by it.
func TestEveryMigrationAppliesAsTheNonSuperuserMigrationLogin(t *testing.T) {
	admin, mig, _ := nonSuperMigrated(t)
	var super, createRole, bypass bool
	if err := mig.QueryRow(ctx(t), `SELECT r.rolsuper, r.rolcreaterole, r.rolbypassrls FROM pg_roles r WHERE r.rolname = session_user`).Scan(&super, &createRole, &bypass); err != nil || super || createRole || bypass {
		t.Fatalf("the migration login is superuser %v, createrole %v, bypassrls %v (%v): the test needs a plain role", super, createRole, bypass, err)
	}
	files, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var sqlFiles int
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".sql") {
			sqlFiles++
		}
	}
	var applied int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM schema_migration`).Scan(&applied); err != nil || applied != sqlFiles {
		t.Fatalf("%d migrations recorded for %d files (%v)", applied, sqlFiles, err)
	}
}

// REQ-TRU-016, REQ-SEC-004 (A920; SR's P1 on noema#1188): bind_tenant_pack binds a pack when the migration login is not a superuser, and Trust still reads only its own tenant's bindings.
func TestBindTenantPackWorksForTheNonSuperuserMigrationLogin(t *testing.T) {
	admin, mig, dsn := nonSuperMigrated(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	if _, err := mig.Exec(ctx(t), `SELECT bind_tenant_pack('ten_a', 'va@1', $1, 'en-NG')`, tpHashA); err != nil {
		t.Fatalf("bind_tenant_pack as the non-superuser migration login: %v", err)
	}
	if _, err := mig.Exec(ctx(t), `SELECT bind_tenant_pack('ten_b', 'va@1', $1, 'en-NG')`, tpHashB); err != nil {
		t.Fatalf("bind_tenant_pack for a second tenant: %v", err)
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM tenant_pack_set`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("%d bindings, want 2 (%v)", n, err)
	}
	trustA := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a") // maps the login: tenant_login is written by the superuser here, as the operator's provisioning does
	var ref, by string
	if err := trustA.QueryRow(ctx(t), `SELECT pack_ref, bound_by FROM tenant_pack_set_of_login()`).Scan(&ref, &by); err != nil || ref != "va@1" || !strings.HasPrefix(by, "nsmig_") {
		t.Fatalf("Trust of ten_a reads %q bound by %q (%v), want its own va@1 bound by the migration login", ref, by, err)
	}
}
