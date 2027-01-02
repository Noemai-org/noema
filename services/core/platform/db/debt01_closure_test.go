package db_test

// SEC-13 (DEBT-01 closure evidence), criterion 2 of the register's removal condition: a receipt reaches execution_receipt only through a verifier that
// holds a public key and cannot sign, with INSERT out of execution_rw's reach. REQ-AUD-006, REQ-EXE-004, INV-04. These tests read the catalog of the
// migrated test cluster and fail on the kinds of change listed in debt01_mutants_test.go, one planted case each (a second function, procedure, view, rule, inheriting table or trigger on the table; a write
// privilege or a membership of noema_migrator for a runtime power; EXECUTE on the key functions; the verifier's trigger or text changed). They do NOT prove that no other path exists: dynamic SQL that never
// names the table, an extension, and the migration login (noema_migrator can register a key and disable the trigger: it is the trust root) are outside what they read.
// They pin a control EXE-08 built (migration 0013); they are not a new control. All identities are SYNTHETIC test roles (AGENT-25).

import (
	"crypto/md5"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/migrations"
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

	// The CASE makes the planner ask pg_has_role only about the named roles. Without it the call can run for every role in the cluster, and a role another package's test drops at that moment fails
	// the query with 'role does not exist' (seen in CI on the bundle's check `tests (1)`: role record_read__ten_bb_t_20001_19).
	// 4. No runtime power can become the owner of the receipt table and the verifier, whatever the INHERIT and SET options of its membership.
	if v := strs("membership", `SELECT r.rolname || ' (member=' || pg_has_role(r.rolname, 'noema_migrator', 'MEMBER')::text || ', set=' || pg_has_role(r.rolname, 'noema_migrator', 'SET')::text || ')'
		FROM pg_roles r WHERE CASE WHEN r.rolname = ANY($1::text[]) THEN (pg_has_role(r.rolname, 'noema_migrator', 'MEMBER') OR pg_has_role(r.rolname, 'noema_migrator', 'SET')) ELSE false END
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

	// 5b. No table inherits from either table, and neither inherits from another: a child's rows appear in a read of the parent, and a grant on the child is a way in the ACL check above never sees.
	if v := strs("inheritance", `SELECT 'child ' || c.relname || ' of ' || p.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid JOIN pg_class p ON p.oid = i.inhparent
		WHERE p.oid IN ('public.execution_receipt'::regclass, 'public.signing_key'::regclass) OR c.oid IN ('public.execution_receipt'::regclass, 'public.signing_key'::regclass) ORDER BY 1`); len(v) != 0 {
		out = append(out, fmt.Sprintf("tables that inherit from or are inherited by the receipt or key table = %v", v))
	}

	// 6. The verifier. The one non-internal trigger that fires on INSERT is execution_receipt_verify, and it runs public.execution_receipt_verify() itself (the function's identity, not its name: a function of
	// the same name in another schema is another function), BEFORE INSERT FOR EACH ROW (tgtype bits 1 row + 2 before + 4 insert = 7), has no WHEN condition and is ENABLE ALWAYS. No other trigger fires on
	// INSERT, so nothing rewrites the row after the verifier ran. The trigger names the pinned function only; what that function does is the body check below.
	triggers := strs("triggers", `SELECT t.tgname || '|' || (t.tgfoid = 'public.execution_receipt_verify()'::regprocedure)::text || '|' || t.tgenabled::text || '|' || (t.tgtype & 31)::text || '|' || (t.tgqual IS NULL)::text
		FROM pg_trigger t WHERE t.tgrelid = 'public.execution_receipt'::regclass AND NOT t.tgisinternal AND (t.tgtype & 4) <> 0 ORDER BY 1`)
	if len(triggers) != 1 || triggers[0] != "execution_receipt_verify|true|A|7|true" {
		out = append(out, fmt.Sprintf("the triggers that fire on INSERT are %v, want exactly [execution_receipt_verify|true|A|7|true]", triggers))
	}
	// The verifier's text is the text migration 0013 created, byte for byte (a comment or a phrase cannot stand in for a call). A later migration that changes the verifier on purpose changes this pin in the
	// same pull request; a change that is not on purpose fails here.
	if v := strs("verifier body", `SELECT p.proname FROM pg_proc p WHERE p.oid = 'public.execution_receipt_verify()'::regprocedure AND md5(p.prosrc) = $1::text`, verifierSourceMD5(t)); len(v) != 1 {
		out = append(out, "the verifier's text is not the text migration 0013 created")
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

// verifierSourceMD5 is the md5 of the body migration 0013 gave execution_receipt_verify: the text between the dollar quotes of its CREATE FUNCTION, read from the embedded migration (merged migrations are never edited).
func verifierSourceMD5(t *testing.T) string {
	t.Helper()
	raw, err := migrations.FS.ReadFile("0013_receipt_signature.sql")
	if err != nil {
		t.Fatalf("read migration 0013: %v", err)
	}
	text := string(raw)
	at := strings.Index(text, "CREATE FUNCTION public.execution_receipt_verify()")
	if at < 0 {
		t.Fatal("migration 0013 no longer holds CREATE FUNCTION public.execution_receipt_verify()")
	}
	open := strings.Index(text[at:], "$$")
	end := strings.Index(text[at+open+2:], "$$")
	if open < 0 || end < 0 {
		t.Fatal("migration 0013's verifier has no dollar-quoted body")
	}
	return fmt.Sprintf("%x", md5.Sum([]byte(text[at+open+2:at+open+2+end])))
}
