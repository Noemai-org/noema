package db_test

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-004, REQ-AUD-001; INV-03, INV-12, INV-25; A1901 item 3, A2028; design note docs/design/operator-console.md section 4.4): the console's database role.
// console_read holds no privilege on any table, may execute exactly two functions, and sees one tenant: the one its login is mapped to. It cannot append to the Record, issue a grant,
// move a mode, change the kill switch or reach any other table, and each attempt is refused by the database, not by the console. All data is SYNTHETIC.

import (
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

type consoleWorld struct {
	admin    *pgxpool.Pool
	dsn      string
	a, b     *pgxpool.Pool
	trustA   *pgxpool.Pool
	unmapped *pgxpool.Pool
}

func newConsoleWorld(t *testing.T) *consoleWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'Tenant A'), ('ten_b', 'Tenant B')`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `SELECT tenant_class_set('ten_a', 'SYNTHETIC')`); err != nil {
		t.Fatal(err)
	}
	w := &consoleWorld{admin: admin, dsn: dsn,
		a: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_a"), b: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_b"),
		trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")}
	return w
}

func TestTheConsoleRoleIsAReadOnlyGroupWithNoPowerAttribute(t *testing.T) {
	w := newConsoleWorld(t)
	var super, login, createDB, createRole, repl, bypass bool
	if err := w.admin.QueryRow(ctx(t), `SELECT rolsuper, rolcanlogin, rolcreatedb, rolcreaterole, rolreplication, rolbypassrls FROM pg_roles WHERE rolname = 'console_read'`).
		Scan(&super, &login, &createDB, &createRole, &repl, &bypass); err != nil {
		t.Fatalf("the group role console_read does not exist: %v", err)
	}
	if super || login || createDB || createRole || repl || bypass {
		t.Errorf("console_read attributes: super=%v login=%v createdb=%v createrole=%v replication=%v bypassrls=%v", super, login, createDB, createRole, repl, bypass)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.roleid JOIN pg_roles g ON g.oid = m.member WHERE g.rolname = 'console_read'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("console_read is a member of %d roles (err %v): it must inherit nothing", n, err)
	}
	// a per-tenant login is a member of console_read and of nothing else
	rows, err := w.admin.Query(ctx(t), `SELECT g.rolname FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.roleid JOIN pg_roles g ON g.oid = m.member WHERE r.rolname = 'console_read'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var login string
		_ = rows.Scan(&login)
		var other int
		if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.roleid WHERE m.member = $1::regrole AND r.rolname <> 'console_read'`, pgx.Identifier{login}.Sanitize()).Scan(&other); err != nil || other != 0 {
			t.Errorf("login %s is also a member of %d other roles", login, other)
		}
	}
}

// The console holds no table privilege at all in this slice (the shell reads through one function). The list of tables it may SELECT, from the later slices, is the only thing that may grow here.
var consoleReadableTables = map[string][]string{}

func TestTheConsoleRoleHoldsNoPrivilegeOnAnyTableExceptTheListed(t *testing.T) {
	w := newConsoleWorld(t)
	rows, err := w.admin.Query(ctx(t), `SELECT c.relname FROM pg_class c WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var rels []string
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		rels = append(rels, n)
	}
	rows.Close()
	if len(rels) < 40 {
		t.Fatalf("only %d relations: the catalog query does not read the schema", len(rels))
	}
	for _, rel := range rels {
		want := map[string]bool{}
		for _, p := range consoleReadableTables[rel] {
			want[p] = true
		}
		for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
			var got bool
			if err := w.admin.QueryRow(ctx(t), `SELECT has_table_privilege('console_read', $1, $2)`, "public."+rel, priv).Scan(&got); err != nil {
				// a sequence takes other privilege names
				continue
			}
			if got != want[priv] {
				t.Errorf("console_read: %s on %s is %v, want %v", priv, rel, got, want[priv])
			}
		}
		for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "REFERENCES"} {
			var got bool
			if err := w.admin.QueryRow(ctx(t), `SELECT has_any_column_privilege('console_read', $1, $2)`, "public."+rel, priv).Scan(&got); err == nil && got && !want[priv] {
				t.Errorf("console_read holds a column-level %s on %s", priv, rel)
			}
		}
	}
	var seq bool
	if err := w.admin.QueryRow(ctx(t), `SELECT bool_or(has_sequence_privilege('console_read', c.oid, 'USAGE') OR has_sequence_privilege('console_read', c.oid, 'UPDATE')) FROM pg_class c WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'S'`).Scan(&seq); err == nil && seq {
		t.Error("console_read may use a sequence")
	}
	var createOnSchema bool
	_ = w.admin.QueryRow(ctx(t), `SELECT has_schema_privilege('console_read', 'public', 'CREATE')`).Scan(&createOnSchema)
	if createOnSchema {
		t.Error("console_read may create in the public schema")
	}
}

// Every function of the public schema: console_read executes only the twenty named (the shell, the capabilities, the handoffs, UI-08 slice 6's four of the System health screen, slice 4's two of the approvals and actions screens and, from CONSOLE-5, eight of the dashboard and the analytics), and a login's membership brings no other.
func TestTheConsoleRoleMayExecuteExactlyItsReviewedFunctions(t *testing.T) {
	w := newConsoleWorld(t)
	rows, err := w.admin.Query(ctx(t), `SELECT p.oid::regprocedure::text FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace AND p.prokind IN ('f', 'p') AND p.prorettype <> 'trigger'::regtype AND has_function_privilege('console_read', p.oid, 'EXECUTE') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		got = append(got, s)
	}
	tz := "timestamp with time zone"
	want := []string{"console_approvals_t(" + tz + "," + tz + "," + tz + ")", "console_approvals_t(text,text," + tz + ",text,integer)", "console_actions_t(text," + tz + ",text,integer)", "console_health_acknowledged_t()", "console_health_connectors_t()", "console_health_failovers_t()", "console_health_keys_t()", "console_health_verification_t()", "console_health_anchor_voided_t()", "console_action_requirements_t(" + tz + "," + tz + ")", "console_capability_pending_t(text)", "console_capability_settings_t(integer)", "console_analytics_actions_t(" + tz + "," + tz + "," + tz + ")",
		"console_decisions_t(" + tz + "," + tz + ")", "console_exposure_limits_t()", "console_exposure_t(" + tz + "," + tz + ")", "console_handoff_facts_t(" + tz + "," + tz + ")", "console_login_tenant()",
		"console_receipts_t(" + tz + "," + tz + ")", "console_shell_t()", "console_versions_t(" + tz + "," + tz + ")", "handoff_list_t(boolean,bigint,integer)", "handoff_waiting_t()"}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("console_read may execute %v, want exactly the twenty-three functions of its reviewed list %v", got, want)
	}
	for _, fn := range []string{"console_login_tenant()", "console_shell_t()", "console_capability_settings_t(integer)", "console_capability_pending_t(text)", "console_health_acknowledged_t()", "console_health_connectors_t()", "console_health_failovers_t()", "console_health_keys_t()", "console_health_verification_t()", "console_health_anchor_voided_t()", "console_action_requirements_t(timestamp with time zone,timestamp with time zone)", "handoff_list_t(boolean,bigint,integer)", "handoff_waiting_t()", "console_approvals_t(text,text,timestamp with time zone,text,integer)", "console_actions_t(text,timestamp with time zone,text,integer)"} {
		var pub, trust bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('public', $1::regprocedure, 'EXECUTE'), has_function_privilege('trust_rw', $1::regprocedure, 'EXECUTE')`, fn).Scan(&pub, &trust); err != nil {
			t.Fatal(err)
		}
		if pub || trust {
			t.Errorf("%s is executable by PUBLIC=%v trust_rw=%v", fn, pub, trust)
		}
	}
}

// INV-03, INV-25 and the brief: the console cannot write the Record, issue a grant, move a mode, change the switch or read what is not its own. The database refuses each.
func TestTheConsoleLoginCannotWriteOrReadAnythingElse(t *testing.T) {
	w := newConsoleWorld(t)
	for name, stmt := range map[string]string{
		"append to the Record":         `INSERT INTO record_event (event_id, tenant_id, seq, prev_hash, hash, written_by, event_type, object_ref, payload_hash, correlation_id, at, schema_version, actor, body) VALUES ('e1','ten_a',1,'h','h1','core-trust','X','o','p','c',now(),'1','a','{}')`,
		"record_insert_t":              `SELECT record_insert_t('e1', 1, 'p', 'h', 'core-trust', 'X', 'o', 'ph', 'c', now(), '1', 'a', '{}'::jsonb, NULL)`,
		"record_lock_head_t":           `SELECT * FROM record_lock_head_t()`,
		"issue a grant":                `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version) VALUES ('g1','ten_a','d','n','{}','p','v')`,
		"read a grant":                 `SELECT * FROM decision_grant`,
		"read the Record":              `SELECT * FROM record_event`,
		"read the chain heads":         `SELECT * FROM record_chain_head`,
		"read the tenant table":        `SELECT * FROM tenant`,
		"read the login map":           `SELECT * FROM tenant_login`,
		"read the tenant class":        `SELECT * FROM tenant_class`,
		"change the kill switch":       `UPDATE tenant SET kill_switch = false`,
		"kill_switch_apply_t":          `SELECT kill_switch_apply_t(false)`,
		"engage a scope":               `SELECT kill_switch_scope_apply_t('CAPABILITY', 'x', true)`,
		"move a mode":                  `SELECT capability_mode_apply_t('c', 's', 0, true, 'SHADOW', NULL, NULL, 'x')`,
		"spend an operator token":      `SELECT operator_token_spend_t('t', 'p', now())`,
		"read the tenant class helper": `SELECT capability_mode_tenant_class_t()`,
		"read the mode config":         `SELECT * FROM capability_mode_config`,
		"create a table":               `CREATE TABLE console_x (a int)`,
		"truncate":                     `TRUNCATE tenant`,
		"set role to trust":            `SET ROLE trust_rw`,
		"set role to the owner":        `SET ROLE record_append`,
	} {
		_, err := w.a.Exec(ctx(t), stmt)
		if err == nil {
			t.Errorf("%s: the console login was allowed", name)
			continue
		}
		if c := sqlState(err); c != "42501" && c != "42883" {
			t.Errorf("%s: refused with %q (%v), want insufficient_privilege", name, c, err)
		}
	}
}

func TestEachLoginSeesOnlyItsOwnTenant(t *testing.T) {
	w := newConsoleWorld(t)
	var ta, tb string
	if err := w.a.QueryRow(ctx(t), `SELECT console_login_tenant()`).Scan(&ta); err != nil || ta != "ten_a" {
		t.Fatalf("login A: %q %v", ta, err)
	}
	if err := w.b.QueryRow(ctx(t), `SELECT console_login_tenant()`).Scan(&tb); err != nil || tb != "ten_b" {
		t.Fatalf("login B: %q %v", tb, err)
	}
	read := func(p *pgxpool.Pool) (name, class string, on bool, brakes int64, err error) {
		var id string
		err = p.QueryRow(ctx(t), `SELECT o_tenant_id, o_name, o_class, o_kill_switch, o_scoped_brakes FROM console_shell_t()`).Scan(&id, &name, &class, &on, &brakes)
		if err == nil && name != "Tenant "+strings.ToUpper(strings.TrimPrefix(id, "ten_")) {
			t.Errorf("console_shell_t answered tenant %s with the name %q", id, name)
		}
		return
	}
	n, c, on, br, err := read(w.a)
	if err != nil || n != "Tenant A" || c != "SYNTHETIC" || on || br != 0 {
		t.Fatalf("A: %q %q %v %d %v", n, c, on, br, err)
	}
	n, c, on, br, err = read(w.b)
	if err != nil || n != "Tenant B" || c != "REAL" || on || br != 0 { // no class row reads as REAL, the safer reading
		t.Fatalf("B: %q %q %v %d %v", n, c, on, br, err)
	}
	// the switch and two engaged scopes and one cleared, of tenant A only
	if _, err := w.admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by) VALUES ('ten_a','CAPABILITY','c1',true,'x'),('ten_a','PRINCIPAL','p1',true,'x'),('ten_a','CAPABILITY','c2',false,'x'),('ten_b','CAPABILITY','c9',true,'x')`); err != nil {
		t.Fatal(err)
	}
	n, c, on, br, err = read(w.a)
	if err != nil || !on || br != 2 || n != "Tenant A" {
		t.Fatalf("A after: %q %q %v %d %v", n, c, on, br, err)
	}
	n, c, on, br, err = read(w.b)
	if err != nil || on || br != 1 || n != "Tenant B" {
		t.Fatalf("B after: %q %q %v %d %v (another tenant's switch or brake leaked)", n, c, on, br, err)
	}
}

func TestALoginWithNoTenantMappingSeesNothing(t *testing.T) {
	w := newConsoleWorld(t)
	login := "console_read__unmapped_" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_"))
	if len(login) > 60 {
		login = login[:60]
	}
	q := pgx.Identifier{login}.Sanitize()
	if _, err := w.admin.Exec(ctx(t), `CREATE ROLE `+q+` LOGIN IN ROLE console_read`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = w.admin.Exec(ctx(t), `DROP ROLE IF EXISTS `+q) })
	u, _ := url.Parse(w.dsn)
	u.User = url.User(login)
	pool, err := pgxpool.New(ctx(t), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var tn *string
	if err := pool.QueryRow(ctx(t), `SELECT console_login_tenant()`).Scan(&tn); err != nil || tn != nil {
		t.Fatalf("an unmapped login has the tenant %v (%v)", tn, err)
	}
	if _, err := pool.Exec(ctx(t), `SELECT * FROM console_shell_t()`); sqlState(err) != "42501" {
		t.Fatalf("an unmapped login read the shell: %v", err)
	}
}

// A login mapped to another power cannot use the console's two functions, and a console login cannot use theirs.
func TestOtherPowersCannotCallTheConsoleFunctions(t *testing.T) {
	w := newConsoleWorld(t)
	for _, stmt := range []string{`SELECT console_login_tenant()`, `SELECT * FROM console_shell_t()`} {
		if _, err := w.trustA.Exec(ctx(t), stmt); sqlState(err) != "42501" {
			t.Errorf("a Trust login ran %s: %v", stmt, err)
		}
	}
	for _, stmt := range []string{`SELECT * FROM decision_record`, `SELECT decision_login_tenant()`} {
		if _, err := w.a.Exec(ctx(t), stmt); sqlState(err) != "42501" {
			t.Errorf("the console login ran %s: %v", stmt, err)
		}
	}
}

func TestProvisioningMapsAConsoleLoginToItsGroupAndOnlyThat(t *testing.T) {
	w := newConsoleWorld(t)
	mk := func(name, group string) {
		q := pgx.Identifier{name}.Sanitize()
		if _, err := w.admin.Exec(ctx(t), `CREATE ROLE `+q+` LOGIN IN ROLE `+pgx.Identifier{group}.Sanitize()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = w.admin.Exec(ctx(t), `DROP ROLE IF EXISTS `+q) })
	}
	suffix := strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_"))
	if len(suffix) > 30 {
		suffix = suffix[:30]
	}
	good, wrong := "console_read__p_"+suffix, "trust_rw__p_"+suffix
	mk(good, "console_read")
	mk(wrong, "trust_rw")
	if _, err := w.admin.Exec(ctx(t), `SELECT provision_tenant_login($1, 'console_read', 'ten_a')`, good); err != nil {
		t.Fatalf("a console login was refused: %v", err)
	}
	if _, err := w.admin.Exec(ctx(t), `SELECT provision_tenant_login($1, 'console_read', 'ten_a')`, wrong); err == nil {
		t.Error("a Trust login was mapped as a console login")
	}
	if _, err := w.admin.Exec(ctx(t), `SELECT provision_tenant_login($1, 'trust', 'ten_a')`, good); err == nil {
		t.Error("a console login was mapped as a Trust login")
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO tenant_login (login_role, power, tenant_id) VALUES ('x_bogus', 'console_write', 'ten_a')`); err == nil {
		t.Error("the power list accepts console_write")
	}
	var pw string
	if err := w.admin.QueryRow(ctx(t), `SELECT power FROM tenant_login WHERE login_role = $1`, good).Scan(&pw); err != nil || pw != "console_read" {
		t.Errorf("mapped power %q %v", pw, err)
	}
}

// The Record's own login check must not accept a console login for a read or a write: the console reads no Record in this slice.
func TestAConsoleLoginIsNotARecordLogin(t *testing.T) {
	w := newConsoleWorld(t)
	for _, kind := range []string{"read", "write"} {
		_, e := w.a.Exec(ctx(t), `SELECT record_login_tenant('`+kind+`')`)
		if sqlState(e) != "42501" {
			t.Errorf("record_login_tenant(%s) by a console login: %v", kind, e)
		}
	}
}

// UI-08 slice 3 (REQ-TRU-010, INV-03, INV-12; A1891): the console login reads the handoff list and count of its own tenant and can call none of the functions that open a handoff or append to the Record:
// the opening is the control plane's, behind its own operator token. Each attempt is refused by the database, not by the console.
func TestTheConsoleLoginCannotOpenAHandoff(t *testing.T) {
	w := newConsoleWorld(t)
	for _, stmt := range []string{
		`SELECT * FROM handoff_open_lock_t('hof_aa')`, `SELECT handoff_open_apply_t('evt_aa')`, `SELECT handoff_one('ten_a', 'hof_aa')`,
		`INSERT INTO handoff_opened (tenant_id, handoff_ref, opened_by, opened_at, event_id) VALUES ('ten_a', 'hof_aa', 'operator:x', now(), 'evt_aa')`,
		`SELECT * FROM handoff_item`, `SELECT * FROM handoff_verified`, `SELECT * FROM handoff_opened`,
	} {
		if _, err := w.a.Exec(ctx(t), stmt); sqlState(err) != "42501" {
			t.Errorf("%s: SQLSTATE %q, want 42501", stmt, sqlState(err))
		}
	}
	// the two it may call answer for its own tenant only, and a login of another power is refused inside
	for _, stmt := range []string{`SELECT count(*) FROM handoff_list_t(false, NULL, 10)`, `SELECT handoff_waiting_t()`} {
		if _, err := w.a.Exec(ctx(t), stmt); err != nil {
			t.Errorf("%s: %v", stmt, err)
		}
		if _, err := w.trustA.Exec(ctx(t), stmt); sqlState(err) != "42501" {
			t.Errorf("a trust login: %s: SQLSTATE %q, want 42501", stmt, sqlState(err))
		}
	}
}
