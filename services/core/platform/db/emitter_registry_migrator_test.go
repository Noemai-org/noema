package db_test

// REC-17, A952 and A920 (REQ-AUD-008, REQ-SEC-004): who may execute provision_emitter_login, and 0056 applied by the deployment's migration login, which is not a superuser. The harness
// of the other tests migrates as the cluster's superuser. A920's general test of every migration is on noema#1188; this one has its own names so that both can merge. SYNTHETIC.

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

const provisionFn = `provision_emitter_login(text, text, text)`

func TestOnlyTheMigratorIsGrantedProvisionEmitterLogin(t *testing.T) {
	w := newTenantWorld(t)
	var public, migrator bool
	// grantee 0 is PUBLIC. The explicit grants are read, so that a privilege reached only through membership does not count as the migrator's grant.
	if err := w.admin.QueryRow(ctx(t), `SELECT bool_or(a.grantee = 0), bool_or(a.grantee = 'noema_migrator'::regrole)
		FROM pg_proc p, LATERAL aclexplode(p.proacl) a WHERE p.oid = $1::regprocedure AND a.privilege_type = 'EXECUTE'`, provisionFn).Scan(&public, &migrator); err != nil {
		t.Fatal(err)
	}
	if public || !migrator {
		t.Fatalf("EXECUTE granted to PUBLIC %v, to noema_migrator %v; want false and true", public, migrator)
	}
	var others []string
	if err := w.admin.QueryRow(ctx(t), `SELECT coalesce(array_agg(r.rolname::text ORDER BY 1), '{}') FROM pg_proc p, LATERAL aclexplode(p.proacl) a JOIN pg_roles r ON r.oid = a.grantee
		WHERE p.oid = $1::regprocedure AND NOT r.rolsuper AND r.rolname NOT IN ('noema_migrator', 'record_append')`, provisionFn).Scan(&others); err != nil {
		t.Fatal(err)
	}
	if len(others) != 0 {
		t.Fatalf("EXECUTE is also granted to %v", others)
	}
}

func TestATenantLoginCannotExecuteProvisionEmitterLogin(t *testing.T) {
	w := newTenantWorld(t)
	target := "emit_priv_" + w.suffix
	createEmitterRole(t, w, target, "record_emitter")
	logins := map[string]*pgxpool.Pool{
		"trust_rw":     testpg.TenantLogin(t, w.admin, w.dsn, "trust_rw", "ten_a"),
		"execution_rw": w.login(t, w.name("execution_rw", "ten_a")), // the world already holds these two
		"record_read":  w.login(t, w.name("record_read", "ten_a")),
	}
	for group, pool := range logins {
		_, err := pool.Exec(ctx(t), `SELECT provision_emitter_login($1, 'ten_a', 'core-edge')`, target)
		wantCode(t, err, denied, "a "+group+" tenant login executing provision_emitter_login")
	}
}

// emitterMigrator makes an empty database owned by noema_migrator, as init.sh does, and migrates it through a member of noema_migrator that is nothing more.
func emitterMigrator(t *testing.T) (admin, mig *pgxpool.Pool) {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	login := "emmig_" + dbName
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
	return admin, mig
}

func TestTheEmitterRegistryAppliesAndProvisionsAsTheNonSuperuserMigrationLogin(t *testing.T) {
	admin, mig := emitterMigrator(t)
	var emitters []string
	if err := admin.QueryRow(ctx(t), `SELECT array_agg(emitter ORDER BY emitter COLLATE "C") FROM emitter_registry`).Scan(&emitters); err != nil || !slices.Contains(emitters, "core-edge") || len(emitters) != len(after0056()) {
		t.Fatalf("the registry after a non-superuser migration holds %v (%v)", emitters, err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	var dbName string
	if err := admin.QueryRow(ctx(t), `SELECT current_database()`).Scan(&dbName); err != nil {
		t.Fatal(err)
	}
	target := "emit_ns_" + dbName
	if _, err := admin.Exec(ctx(t), `CREATE ROLE `+pgx.Identifier{target}.Sanitize()+` LOGIN IN ROLE record_emitter`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(ctx(t), `DROP ROLE IF EXISTS `+pgx.Identifier{target}.Sanitize()) })
	if _, err := mig.Exec(ctx(t), `SELECT provision_emitter_login($1, 'ten_a', 'core-edge')`, target); err != nil {
		t.Fatalf("provision_emitter_login as the non-superuser migration login: %v", err)
	}
}
