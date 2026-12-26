package modesource_test

// TRU-22 (REQ-TRU-017, REQ-SEC-004): the real provisioning script, run against a real PostgreSQL with every migration, gives each tenant its class through tenant_class_set, never changes one, and stops on a
// class that differs from the stored one. The script is deploy/compose/postgres/provision-tenants.sh; its dry run and its refusals of a setting out of form are tested by test_provision_env.sh. SYNTHETIC.

import (
	"github.com/jackc/pgx/v5"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// quote is a SQL string literal of a role name made here from constants.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func runProvision(t *testing.T, dsn string, extra ...string) (string, error) {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pass, _ := u.User.Password()
	script, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "deploy", "compose", "postgres", "provision-tenants.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", script)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "PGHOST=" + u.Hostname(), "PGPORT=" + u.Port(), "PGUSER=" + u.User.Username(), "PGPASSWORD=" + pass,
		"PGDATABASE=" + strings.TrimPrefix(u.Path, "/"), "NOEMA_ENV_FILE=/nonexistent", "NOEMA_TENANTS=ten_aa ten_bb"}, extra...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestTheProvisioningScriptSetsEachTenantsClassOnceAndNeverChangesIt(t *testing.T) {
	if _, err := exec.LookPath("psql"); err != nil {
		t.Skip("psql is not installed here; CI has it")
	}
	w := newWorld(t)
	dsn := w.dsn
	// the login roles the script maps are made by deploy/compose/postgres/init.sh in a deployment; here, one for each group and tenant, with no password. A role is cluster-wide, so each is made only if absent.
	for _, tenant := range []string{tenantA, tenantB} {
		roles := map[string]string{"record_emitter__" + tenant + "__core-edge": "record_emitter"}
		for _, group := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read"} {
			roles[group+"__"+tenant] = group
		}
		for role, group := range roles {
			if _, err := w.admin.Exec(ctx(t), `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = `+quote(role)+`) THEN CREATE ROLE `+pgx.Identifier{role}.Sanitize()+` LOGIN IN ROLE `+pgx.Identifier{group}.Sanitize()+`; END IF; END $$`); err != nil {
				t.Fatal(err)
			}
		}
	}
	out, err := runProvision(t, dsn, "NOEMA_TENANT_CLASSES=ten_aa=SYNTHETIC ten_bb=REAL")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	class := func(tenant string) string {
		var c string
		if err := w.admin.QueryRow(ctx(t), `SELECT coalesce((SELECT class FROM tenant_class WHERE tenant_id = $1), 'NONE')`, tenant).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	if a, b := class("ten_aa"), class("ten_bb"); a != "SYNTHETIC" || b != "REAL" {
		t.Fatalf("classes %s %s", a, b)
	}
	// run again: the same classes are left alone
	if out, err := runProvision(t, dsn, "NOEMA_TENANT_CLASSES=ten_aa=SYNTHETIC ten_bb=REAL"); err != nil {
		t.Fatalf("a second run: %v\n%s", err, out)
	}
	// a different class stops the script and changes nothing
	if out, err := runProvision(t, dsn, "NOEMA_TENANT_CLASSES=ten_bb=SYNTHETIC"); err == nil {
		t.Fatalf("a class was changed:\n%s", out)
	}
	if b := class("ten_bb"); b != "REAL" {
		t.Fatalf("ten_bb is now %s", b)
	}
	// a tenant the setting does not name has no row and is real to the control plane
	if out, err := runProvision(t, dsn); err != nil {
		t.Fatalf("a run with no classes: %v\n%s", err, out)
	}
}
