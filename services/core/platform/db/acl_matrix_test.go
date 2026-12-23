package db_test

// A1794 survivor kills: an exact privilege matrix for the tables and functions of the modes migrations. A grant that nothing exercises (an extra UPDATE or DELETE that a trigger would still refuse) is a
// widening all the same, and the one on tenant_pack_set already happened once. Every role the database knows is asked every privilege; the answer must be the one named here, and PUBLIC holds none. All SYNTHETIC.

import "testing"

// aclRoles is every role a running service or a reader can act as, plus the verify role: the same set as the tenant_pack_set matrix.
func aclRoles() []string {
	return append(append([]string{}, groupRolesForProvisioning...), "evidence_verify", "public")
}

var aclTablePrivileges = []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"}

// assertTableACL asks every role every table privilege on one table, and the column privileges that has_table_privilege does not see. allowed maps a role to the privileges it holds, and nothing else is held.
func assertTableACL(t *testing.T, w *cfWorld, table string, allowed map[string][]string) {
	t.Helper()
	for _, role := range aclRoles() {
		want := map[string]bool{}
		for _, p := range allowed[role] {
			want[p] = true
		}
		for _, priv := range aclTablePrivileges {
			var got bool
			if err := w.admin.QueryRow(ctx(t), `SELECT has_table_privilege($1, $2, $3)`, role, "public."+table, priv).Scan(&got); err != nil {
				t.Fatalf("%s %s on %s: %v", role, priv, table, err)
			}
			if got != want[priv] {
				t.Errorf("%s: %s on %s is %v, want %v", role, priv, table, got, want[priv])
			}
		}
		for _, priv := range []string{"UPDATE", "REFERENCES"} {
			if want[priv] {
				continue
			}
			var got bool
			if err := w.admin.QueryRow(ctx(t), `SELECT has_any_column_privilege($1, $2, $3)`, role, "public."+table, priv).Scan(&got); err != nil {
				t.Fatalf("%s column %s on %s: %v", role, priv, table, err)
			}
			if got {
				t.Errorf("%s: a column-level %s on %s is held", role, priv, table)
			}
		}
	}
}

// assertFunctionACL asks every role EXECUTE on one function: exactly the roles named hold it, and PUBLIC never does.
func assertFunctionACL(t *testing.T, w *cfWorld, sig string, executors ...string) {
	t.Helper()
	want := map[string]bool{}
	for _, r := range executors {
		want[r] = true
	}
	for _, role := range aclRoles() {
		var got bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege($1, $2::regprocedure, 'EXECUTE')`, role, sig).Scan(&got); err != nil {
			t.Fatalf("%s EXECUTE on %s: %v", role, sig, err)
		}
		if got != want[role] {
			t.Errorf("%s: EXECUTE on %s is %v, want %v", role, sig, got, want[role])
		}
	}
}

// REQ-TRU-017, REQ-SEC-004, REQ-AUD-001 (A1794, mutant D4c): operator_token_spent (0082) is insert-only. record_append, the owner of the one function that writes it, may SELECT and INSERT; no role may
// UPDATE, DELETE, TRUNCATE, REFERENCE or TRIGGER; PUBLIC holds nothing; and operator_token_spend_t is executable by record_emitter and its owner record_append only.
func TestOperatorTokenSpentHasTheExactPrivilegesAndIsInsertOnly(t *testing.T) {
	w := newCfWorld(t)
	assertTableACL(t, w, "operator_token_spent", map[string][]string{"record_append": {"SELECT", "INSERT"}})
	assertFunctionACL(t, w, "public.operator_token_spend_t(text, text, timestamptz)", "record_emitter", "record_append") // record_append owns it
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO operator_token_spent (tenant_id, token_id, spent_by, spent_at) VALUES ('ten_a', 'jti1', 'operator:x', now())`); err != nil {
		t.Fatal(err)
	}
	// the privilege check above is on the ACL; this is the rows' side: the owner's own UPDATE, DELETE and TRUNCATE are refused by the triggers.
	for _, stmt := range []string{`UPDATE operator_token_spent SET spent_by = 'operator:x'`, `DELETE FROM operator_token_spent`, `TRUNCATE operator_token_spent`} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was allowed", stmt)
		}
	}
}
