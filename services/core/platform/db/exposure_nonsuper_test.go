package db_test

// A920 (Architect, 6 Dec 2026), REQ-SEC-004, REQ-AUD-001: the exposure meter's provisioning function works as the migration login the deployment uses (noema#1188 carries the guard that applies every migration as that login; this file keeps its own copy of the helper until that merges, and the copy is then removed). deploy/compose/postgres/init.sh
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

// exposureNonSuperMigrated makes an empty database, owned by noema_migrator as in init.sh, and migrates it through a login that is a member of noema_migrator and nothing more (no superuser, no
// CREATEROLE, no CREATEDB, no BYPASSRLS). It returns the superuser pool (for seeding what only the operator's superuser may write, such as a tenant row) and the migration login's pool.
func exposureNonSuperMigrated(t *testing.T) (admin, mig *pgxpool.Pool, dsn string) {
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
	c, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := db.Migrate(c, mig, migrations.FS); err != nil {
		t.Fatalf("migrate as the non-superuser migration login: %v", err)
	}
	return admin, mig, dsn
}

// REQ-TRU-014, REQ-SEC-004 (A920; C2's P1 on noema#1184): provision_exposure_envelope provisions an envelope when the migration login is not a superuser, and Trust still reads and reserves on
// its own tenant's meter only.
func TestProvisionExposureEnvelopeWorksForTheNonSuperuserMigrationLogin(t *testing.T) {
	admin, mig, dsn := exposureNonSuperMigrated(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	if _, err := mig.Exec(ctx(t), `SELECT provision_exposure_envelope('ten_a', 'NGN', 1000)`); err != nil {
		t.Fatalf("provision_exposure_envelope as the non-superuser migration login: %v", err)
	}
	trustA := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")
	trustB := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_b")
	for _, id := range []string{"dec_1", "dec_2"} { // the ALLOW decisions Trust's recorder wrote before the spend (A1010, P2 8)
		if _, err := admin.Exec(ctx(t), decisionRow(id, "ten_a", "ALLOW")); err != nil {
			t.Fatal(err)
		}
	}
	var used, limit int64
	if err := trustA.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_reserve('NGN', 300, 'dec_1')`).Scan(&used, &limit); err != nil || used != 300 || limit != 1000 {
		t.Fatalf("reserve as Trust of ten_a: used %d limit %d (%v)", used, limit, err)
	}
	if err := trustA.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_read('NGN')`).Scan(&used, &limit); err != nil || used != 300 || limit != 1000 {
		t.Fatalf("read as Trust of ten_a: used %d limit %d (%v)", used, limit, err)
	}
	if err := trustB.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_read('NGN')`).Scan(&used, &limit); err == nil {
		t.Fatalf("Trust of ten_b read ten_a's meter: used %d limit %d", used, limit)
	}
	// C2's P2 4 (A1010): the release and the late success write rows the owner's FORCEd row security binds, and no test ran those policies under a non-superuser owner before. The same for
	// the reader of the tenant's ALLOW decision (P2 8) and the refusals that come from it.
	if err := trustA.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_reserve('NGN', 200, 'dec_2')`).Scan(&used, &limit); err != nil || used != 500 {
		t.Fatalf("second reserve: used %d (%v)", used, err)
	}
	if err := trustA.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_record_late('dec_2')`).Scan(&used, &limit); err != nil || used != 500 {
		t.Fatalf("late success as Trust of ten_a under the non-superuser owner: used %d (%v)", used, err)
	}
	if err := trustA.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_release('dec_1', 'WATCH_CLOSED')`).Scan(&used, &limit); err != nil || used != 200 {
		t.Fatalf("release as Trust of ten_a under the non-superuser owner: used %d (%v)", used, err)
	}
	wantSQLState(t, trustA.QueryRow(ctx(t), `SELECT used_magnitude FROM exposure_reserve('NGN', 10, 'dec_none')`).Scan(&used), "23X07")
	wantSQLState(t, trustA.QueryRow(ctx(t), `SELECT used_magnitude FROM exposure_reserve('NGN', 300, 'dec_1')`).Scan(&used), "23X06")
}
