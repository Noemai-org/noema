package db_test

// SEC-13 (DEBT-01 closure evidence), criterion 2 of the register's removal condition: a receipt reaches execution_receipt only through a verifier that
// holds a public key and cannot sign, with INSERT out of execution_rw's reach. REQ-AUD-006, REQ-EXE-004, INV-04. These tests read the catalog of the
// migrated test cluster, so a later migration that adds a second path into execution_receipt, or hands execution_rw a privilege, fails them.
// They pin a control EXE-08 built (migration 0013); they are not a new control. All identities are SYNTHETIC test roles (AGENT-25).

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// debt01Violations reads the catalog of one migrated database and returns every way a receipt could reach execution_receipt other than receipt_insert and
// its verifying trigger, or a runtime login could reach a signing key. Empty means the control holds. It is shared by the clean-database test and by the planted-fault tests
// (debt01_mutants_test.go), which show that each kind of second path makes it non-empty.
func debt01Violations(t *testing.T, pool *pgxpool.Pool, extraRuntimeRoles ...string) []string {
	t.Helper()
	var out []string
	// strs runs a query whose one column is text and returns what it found, one line per row.
	strs := func(what, q string, args ...any) []string {
		rows, err := pool.Query(ctx(t), q, args...)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		defer rows.Close()
		var found []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			found = append(found, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return found
	}
	def := `(CASE WHEN p.prokind IN ('f', 'p') THEN pg_get_functiondef(p.oid) ELSE '' END)`

	// 1. Every function or procedure, in every schema that is not the system's, whose full definition (the body of a BEGIN ATOMIC function included, which prosrc does not hold) writes the
	// receipt table, with the table name quoted or schema-qualified or not, or builds SQL around its name. Exactly receipt_insert may write it.
	writers := strs("writers", `SELECT n.nspname || '.' || p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname !~ '^pg_toast' AND p.prokind IN ('f', 'p')
		  AND `+def+` ~* '(insert\s+into|merge\s+into|copy|update|delete\s+from|truncate(\s+table)?)\s+(only\s+)?("?[a-z_0-9]+"?\.)?"?execution_receipt"?'
		ORDER BY 1`)
	// A whole-line SQL comment is not a statement: outcome_record_verdict's own comment says EXECUTE (about a privilege) and it reads the table. Only a line that is code counts, so
	// a trailing comment, or '--' inside a string, never hides an EXECUTE.
	dynamic := strs("dynamic writers", `SELECT n.nspname || '.' || p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname !~ '^pg_toast' AND p.prokind IN ('f', 'p')
		  AND regexp_replace(p.prosrc, '(^|\n)[ \t]*--[^\n]*', '', 'g') ~* '\mexecute\M' AND p.prosrc ~* 'execution_receipt'
		ORDER BY 1`)
	if strings.Join(writers, ",") != "public.receipt_insert" {
		out = append(out, fmt.Sprintf("functions that write execution_receipt = %v, want exactly [public.receipt_insert]", writers))
	}
	if len(dynamic) != 0 {
		out = append(out, fmt.Sprintf("functions that build SQL around execution_receipt = %v", dynamic))
	}

	// 2. No view or rule is a way in: an insertable view over the table, or any rule on it.
	if v := strs("views", `SELECT v.relname FROM pg_depend d JOIN pg_rewrite r ON d.classid = 'pg_rewrite'::regclass AND r.oid = d.objid
		JOIN pg_class v ON v.oid = r.ev_class
		WHERE d.refobjid = 'public.execution_receipt'::regclass AND v.oid <> 'public.execution_receipt'::regclass AND v.relkind IN ('v', 'm')
		  AND (pg_relation_is_updatable(v.oid, false) & 8) <> 0`); len(v) != 0 {
		out = append(out, fmt.Sprintf("insertable views over execution_receipt = %v", v))
	}
	if v := strs("rules", `SELECT rulename FROM pg_rules WHERE schemaname = 'public' AND tablename = 'execution_receipt'`); len(v) != 0 {
		out = append(out, fmt.Sprintf("rules on execution_receipt = %v", v))
	}

	// 3. Write privileges, read from the ACLs themselves (so a role another test made in the same cluster adds no noise): no grantee other than the owner, noema_migrator, holds INSERT,
	// UPDATE, DELETE or TRUNCATE on either table, at table level, at column level, or through PUBLIC.
	for _, table := range []string{"execution_receipt", "signing_key"} {
		tableACL := strs("table ACL", `SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END || ' ' || a.privilege_type
			FROM pg_class c, LATERAL aclexplode(c.relacl) a
			WHERE c.oid = ('public.' || $1::text)::regclass AND a.privilege_type IN ('INSERT', 'UPDATE', 'DELETE', 'TRUNCATE')
			  AND (a.grantee = 0 OR pg_get_userbyid(a.grantee) <> 'noema_migrator')
			ORDER BY 1`, table)
		colACL := strs("column ACL", `SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END || ' ' || a.privilege_type || ' (' || att.attname || ')'
			FROM pg_attribute att, LATERAL aclexplode(att.attacl) a
			WHERE att.attrelid = ('public.' || $1::text)::regclass AND att.attacl IS NOT NULL AND a.privilege_type IN ('INSERT', 'UPDATE')
			ORDER BY 1`, table)
		if len(tableACL)+len(colACL) != 0 {
			out = append(out, fmt.Sprintf("write privileges on %s: table %v, columns %v", table, tableACL, colACL))
		}
	}

	// 4. No runtime power can become the owner of the receipt table and the verifier, whatever the INHERIT and SET options of its membership.
	if v := strs("membership", `SELECT r.rolname || ' (member=' || pg_has_role(r.rolname, 'noema_migrator', 'MEMBER')::text || ', set=' || pg_has_role(r.rolname, 'noema_migrator', 'SET')::text || ')'
		FROM pg_roles r WHERE r.rolname = ANY($1::text[]) AND (pg_has_role(r.rolname, 'noema_migrator', 'MEMBER') OR pg_has_role(r.rolname, 'noema_migrator', 'SET'))
		ORDER BY 1`, append([]string{"execution_rw", "trust_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read", "record_append"}, extraRuntimeRoles...)); len(v) != 0 {
		out = append(out, fmt.Sprintf("runtime powers that can become noema_migrator = %v", v))
	}

	// 5. Who may execute the functions: receipt_insert only execution_rw (and its owner); the key functions nobody but their owner. A NULL ACL is the default, EXECUTE for PUBLIC.
	for _, fn := range []struct{ sig, allowed string }{
		{"public.receipt_insert(text, text, text, bigint, text, text, text, text, text, timestamptz, jsonb, text, text, bytea, timestamptz)", "execution_rw"},
		{"public.key_register(text, integer, bytea)", ""},
		{"public.key_retire(text)", ""},
		{"public.key_revoke(text, timestamptz)", ""},
	} {
		callers := strs("execute ACL", `SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END
			FROM pg_proc p, LATERAL aclexplode(COALESCE(p.proacl, acldefault('f', p.proowner))) a
			WHERE p.oid = $1::text::regprocedure AND a.privilege_type = 'EXECUTE'
			  AND (a.grantee = 0 OR (pg_get_userbyid(a.grantee) <> 'noema_migrator' AND pg_get_userbyid(a.grantee) <> $2::text))
			ORDER BY 1`, fn.sig, fn.allowed)
		if len(callers) != 0 {
			out = append(out, fmt.Sprintf("EXECUTE on %s is held by %v, want only %q", fn.sig, callers, fn.allowed))
		}
	}

	// 6. The verifier: the trigger execution_receipt_verify runs the function of the same name, BEFORE INSERT FOR EACH ROW (tgtype bits 1 row + 2 before + 4 insert = 7), has no WHEN condition,
	// is ENABLE ALWAYS, and the function body still checks the signature.
	triggers := strs("triggers", `SELECT t.tgname || '|' || f.proname || '|' || t.tgenabled::text || '|' || (t.tgtype & 31)::text || '|' || (t.tgqual IS NULL)::text
		FROM pg_trigger t JOIN pg_proc f ON f.oid = t.tgfoid
		WHERE t.tgrelid = 'public.execution_receipt'::regclass AND NOT t.tgisinternal AND t.tgname = 'execution_receipt_verify'`)
	if len(triggers) != 1 || triggers[0] != "execution_receipt_verify|execution_receipt_verify|A|7|true" {
		out = append(out, fmt.Sprintf("the verifying trigger is %v, want [execution_receipt_verify|execution_receipt_verify|A|7|true]", triggers))
	}
	if v := strs("verifier body", `SELECT p.proname FROM pg_proc p WHERE p.oid = 'public.execution_receipt_verify()'::regprocedure
		AND p.prosrc ~ 'noema_sig\.verify\(\s*''receipt''' AND p.prosrc ~ 'signature not verified'`); len(v) != 1 {
		out = append(out, "the verifier no longer calls noema_sig.verify for a receipt and refuses on failure")
	}
	return out
}

// REQ-AUD-006, REQ-EXE-004, INV-04: on the migrated schema the control holds.
func TestDebt01TheReceiptTableHasOneWriterAndOnlyTheVerifierFeedsIt(t *testing.T) {
	pool := migrated(t)
	if v := debt01Violations(t, pool); len(v) != 0 {
		t.Fatalf("DEBT-01 criterion 2 does not hold on the migrated schema: %v", v)
	}
}
