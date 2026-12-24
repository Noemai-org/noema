package db_test

// SEC-04, ADV-14, REQ-SEC-006 (A1963): the control plane's operations at the database. A policy publication, a kill switch change and a key rotation are refused for every login a runtime
// process holds, and only the operations path may make them: the tenant's admin emitter login through its functions for a publication and the switch, and the migration role's deploy step for
// a key. The HTTP half of the matrix is edge/authz_matrix_test.go and cmd/ops/opslistener. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const (
	matrixTenant = "ten_aa"
	matrixOther  = "ten_bb"
	matrixHash   = "sha256:00000000000000000000000000000000000000000000000000000000000000aa"
	matrixInsert = `INSERT INTO policy_publication (tenant_id, policy_id, version, version_key, published_by, document_hash)
		VALUES ('ten_aa', 'sim.pol', '1.0', ARRAY[1,0,0], session_user::text, '` + matrixHash + `')`
	matrixPublish = `SELECT policy_publish_t('ten_aa', 'sim.pol', '1.0', '` + matrixHash + `')`
)

// controlOps are the operations of the control plane as a login would try them, and what the refusal must leave unchanged.
var controlOps = []struct{ name, sql string }{
	{"publish a policy by a row", matrixInsert},
	{"publish a policy by the function", matrixPublish},
	{"set the kill switch", `SELECT kill_switch_apply_t(true)`},
	{"clear the kill switch", `SELECT kill_switch_apply_t(false)`},
	{"set the switch of one scope", `SELECT kill_switch_scope_apply_t('capability', 'sim.cap', true)`},
	{"register a key", `SELECT key_register('core-trust', 9, decode(repeat('ab', 32), 'hex'))`},
	{"retire a key", `SELECT key_retire('core-trust.ed25519.1')`},
	{"revoke a key", `SELECT key_revoke('core-trust.ed25519.1', now())`},
	{"write a key row", `INSERT INTO signing_key (key_id, identity, version, algorithm, public_key, status, registered_at) VALUES ('core-trust.ed25519.9', 'core-trust', 9, 'ED25519', decode(repeat('ab', 32), 'hex'), 'ACTIVE', now())`},
	{"read what is published as the operator does", `SELECT * FROM policy_active_t('sim.pol')`},
}

func matrixTenants(t *testing.T, admin *pgxpool.Pool) {
	t.Helper()
	for _, id := range []string{matrixTenant, matrixOther} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'T')`, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx(t), `SELECT key_register('core-trust', 1, decode(repeat('cd', 32), 'hex'))`); err != nil {
		t.Fatal(err)
	}
}

// runtimeLogins is one login of every kind a runtime process holds: each power, the Record's readers and every emitter of the registry that is not the operator's.
func runtimeLogins(t *testing.T, admin *pgxpool.Pool, dsn string) map[string]*pgxpool.Pool {
	t.Helper()
	logins := map[string]*pgxpool.Pool{"record_verify": testpg.VerifierLogin(t, admin, dsn), "evidence_verify": testpg.EvidenceVerifyLogin(t, dsn)}
	for _, g := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read"} {
		logins[g] = testpg.TenantLogin(t, admin, dsn, g, matrixTenant)
	}
	rows, err := admin.Query(ctx(t), `SELECT emitter FROM emitter_registry WHERE login_power = 'record_emitter' AND emitter <> 'admin' ORDER BY emitter`)
	if err != nil {
		t.Fatal(err)
	}
	var emitters []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			t.Fatal(err)
		}
		emitters = append(emitters, e)
	}
	if err := rows.Err(); err != nil || len(emitters) < 3 {
		t.Fatalf("emitters %v, %v", emitters, err)
	}
	for _, e := range emitters {
		logins["emitter "+e] = testpg.EmitterLogin(t, admin, dsn, matrixTenant, e)
	}
	return logins
}

// controlState is everything the operations could change, as one text, read by the administrator.
func controlState(t *testing.T, admin *pgxpool.Pool) string {
	t.Helper()
	var s string
	if err := admin.QueryRow(ctx(t), `SELECT (SELECT count(*) FROM policy_publication) || '|' || (SELECT string_agg(tenant_id || kill_switch::text, ',' ORDER BY tenant_id) FROM tenant)
		|| '|' || (SELECT count(*) FROM kill_switch_scope) || '|' || (SELECT string_agg(key_id || status, ',' ORDER BY key_id) FROM signing_key)`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func refusedAs42501(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "42501"
}

func TestADV14NoRuntimeLoginPublishesAPolicyChangesTheSwitchOrRotatesAKey(t *testing.T) { // ADV-14, REQ-SEC-006, REQ-OPS-003
	admin, dsn := migratedDSN(t)
	matrixTenants(t, admin)
	before := controlState(t, admin)
	for name, p := range runtimeLogins(t, admin, dsn) {
		for _, op := range controlOps {
			_, err := p.Exec(ctx(t), op.sql)
			if !refusedAs42501(err) {
				t.Errorf("%s: %s: got %v, want a refusal (42501)", name, op.name, err)
			}
		}
	}
	if after := controlState(t, admin); after != before {
		t.Errorf("the control plane's state changed: %s, was %s", after, before)
	}
}

// The verifier's login may engage the switch by the column privilege migration 0006 gives it (a broken chain stops writes); it never clears it.
func TestADV14TheVerifierMayEngageTheSwitchAndNeverClearsIt(t *testing.T) { // ADV-14, REQ-SEC-006
	admin, dsn := migratedDSN(t)
	matrixTenants(t, admin)
	if _, err := admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, matrixTenant); err != nil {
		t.Fatal(err)
	}
	if _, err := testpg.VerifierLogin(t, admin, dsn).Exec(ctx(t), `UPDATE tenant SET kill_switch = false WHERE tenant_id = $1`, matrixTenant); !refusedAs42501(err) {
		t.Fatalf("the verifier cleared the switch: %v", err)
	}
}

// The operator's login publishes and changes the switch for its own tenant only, and rotates no key: a key changes only through the migration role's deploy step.
func TestADV14TheOperatorsLoginPublishesAndSwitchesForItsOwnTenantOnly(t *testing.T) { // ADV-14, REQ-SEC-006, INV-12
	admin, dsn := migratedDSN(t)
	matrixTenants(t, admin)
	op := testpg.EmitterLogin(t, admin, dsn, matrixTenant, "admin")
	var publisher, session string
	if err := op.QueryRow(ctx(t), matrixPublish).Scan(&publisher); err != nil {
		t.Fatalf("the operator's publication was refused: %v", err)
	}
	if err := op.QueryRow(ctx(t), `SELECT session_user::text`).Scan(&session); err != nil || publisher != session {
		t.Fatalf("publisher %q, want the login that connected %q (%v)", publisher, session, err)
	}
	for _, q := range []string{`SELECT kill_switch_apply_t(true)`, `SELECT kill_switch_apply_t(false)`} {
		if _, err := op.Exec(ctx(t), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := controlState(t, admin)
	for name, q := range map[string]string{"publish for another tenant": strings.Replace(matrixPublish, "ten_aa", matrixOther, 1), "publish by a row": strings.Replace(matrixInsert, "'1.0'", "'2.0'", 1),
		"register a key": controlOps[5].sql, "retire a key": controlOps[6].sql, "revoke a key": controlOps[7].sql, "write a key row": controlOps[8].sql} {
		if _, err := op.Exec(ctx(t), q); !refusedAs42501(err) {
			t.Errorf("%s: got %v, want a refusal (42501)", name, err)
		}
	}
	if after := controlState(t, admin); after != before {
		t.Errorf("the control plane's state changed: %s, was %s", after, before)
	}
}

// The privileges themselves, by the catalogue, so that a role this file does not list is caught too: no role but the function's owner inserts a publication, and no role but the migration
// role changes a key.
func TestADV14TheCatalogueGivesNoOtherRoleTheRight(t *testing.T) { // ADV-14, REQ-SEC-006
	admin := migrated(t)
	for name, c := range map[string]struct{ q, want string }{
		"insert a publication": {`SELECT coalesce(string_agg(DISTINCT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE a.grantee::regrole::text END, ','), '') FROM pg_class c, aclexplode(c.relacl) a
			WHERE c.oid = 'policy_publication'::regclass AND a.privilege_type = 'INSERT' AND a.grantee <> c.relowner`, "record_append"},
		"insert policies": {`SELECT coalesce(string_agg(r.rolname, ',' ORDER BY r.rolname), '') FROM pg_policy p JOIN pg_roles r ON r.oid = ANY (p.polroles)
			WHERE p.polrelid = 'policy_publication'::regclass AND p.polcmd IN ('a', '*')`, "record_append"},
		"call the publish and the operator's read": {`SELECT coalesce(string_agg(DISTINCT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE a.grantee::regrole::text END, ','), '') FROM pg_proc p, aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
			WHERE p.proname IN ('policy_publish_t', 'policy_active_t') AND a.grantee <> p.proowner`, "record_emitter"},
		"change a key": {`SELECT coalesce(string_agg(DISTINCT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE a.grantee::regrole::text END, ','), '') FROM pg_proc p, aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
			WHERE p.proname IN ('key_register', 'key_retire', 'key_revoke')`, "noema_migrator"},
	} {
		var got string
		if err := admin.QueryRow(context.Background(), c.q).Scan(&got); err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}
