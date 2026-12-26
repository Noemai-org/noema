package db_test

// A2240 (REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-12): the verifier READS as record_verify; its result rows are written by a SEPARATE login, a member of
// record_verify_result, which holds INSERT on record_verification_result and nothing else. So a verifier that is taken over cannot write a result (a forged "CURRENT"), and the writer
// cannot read the Record. Every value is SYNTHETIC. The role itself is created by deploy/compose/postgres/init.sh (a migration never creates one), and by testpg for these tests.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// The writer's one privilege, from the catalog: INSERT on the result table, no column-level or other-table privilege, no function, no schema CREATE, member of nothing.
func TestTheResultWriterHoldsInsertOnTheResultTableAndNothingElse(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `SELECT table_name, privilege_type FROM information_schema.role_table_grants WHERE grantee = 'record_verify_result' AND table_schema = 'public' ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var tbl, priv string
		if err := rows.Scan(&tbl, &priv); err != nil {
			t.Fatal(err)
		}
		got = append(got, tbl+":"+priv)
	}
	rows.Close()
	if len(got) != 1 || got[0] != "record_verification_result:INSERT" {
		t.Fatalf("record_verify_result holds %v, want record_verification_result:INSERT and nothing else", got)
	}
	var cols, funcs, members, memberOf int
	for q, dst := range map[string]*int{
		`SELECT count(*) FROM information_schema.column_privileges WHERE grantee = 'record_verify_result' AND table_schema = 'public' AND privilege_type <> 'INSERT'`:                                                         &cols,
		`SELECT count(*) FROM information_schema.routine_privileges WHERE grantee = 'record_verify_result'`:                                                                                                                   &funcs,
		`SELECT count(*) FROM pg_auth_members m JOIN pg_roles g ON g.oid = m.roleid WHERE g.rolname = 'record_verify_result' AND m.member NOT IN (SELECT oid FROM pg_roles WHERE rolname LIKE 'record\_verify\_result\_\_%')`: &members,
		`SELECT count(*) FROM pg_auth_members m JOIN pg_roles u ON u.oid = m.member WHERE u.rolname = 'record_verify_result'`:                                                                                                 &memberOf,
	} {
		if err := pool.QueryRow(ctx(t), q).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	if cols != 0 || funcs != 0 || members != 0 || memberOf != 0 {
		t.Fatalf("column privileges %d, function privileges %d, members %d, memberships %d: the writer role is not INSERT-only on the one table", cols, funcs, members, memberOf)
	}
	for _, priv := range []string{"SELECT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
		var can bool
		if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege('record_verify_result', 'public.record_verification_result', $1)`, priv).Scan(&can); err != nil || can {
			t.Errorf("record_verify_result holds %s on record_verification_result (err %v)", priv, err)
		}
	}
	var create bool
	if err := pool.QueryRow(ctx(t), `SELECT has_schema_privilege('record_verify_result', 'public', 'CREATE')`).Scan(&create); err != nil || create {
		t.Errorf("record_verify_result can CREATE in public (err %v)", err)
	}
}

// The two roles never meet: neither is a member of the other, so no login of one holds the other's privilege.
func TestTheReaderAndTheWriterAreNotMembersOfEachOther(t *testing.T) {
	pool := migrated(t)
	for _, c := range [][2]string{{"record_verify", "record_verify_result"}, {"record_verify_result", "record_verify"}} {
		var member bool
		if err := pool.QueryRow(ctx(t), `SELECT pg_has_role($1, $2, 'MEMBER')`, c[0], c[1]).Scan(&member); err != nil || member {
			t.Errorf("%s is a member of %s (err %v)", c[0], c[1], err)
		}
	}
}

// The policy: exactly one INSERT policy, for the writer role alone; record_verify has none.
func TestTheOnlyInsertPolicyOnTheResultTableIsTheWriters(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `SELECT policyname, roles::text, cmd, coalesce(qual, ''), coalesce(with_check, '') FROM pg_policies WHERE tablename = 'record_verification_result' AND cmd IN ('INSERT', 'ALL')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var name, roles, cmd, qual, check string
		if err := rows.Scan(&name, &roles, &cmd, &qual, &check); err != nil {
			t.Fatal(err)
		}
		n++
		if cmd != "INSERT" || roles != "{record_verify_result}" || qual != "" || check != "true" {
			t.Errorf("insert policy %s: command %s roles %s using %q check %q, want INSERT for {record_verify_result} with check true", name, cmd, roles, qual, check)
		}
	}
	if n != 1 {
		t.Fatalf("%d insert policies on record_verification_result, want exactly 1", n)
	}
}

// The writer appends for any tenant and can do nothing else: it cannot read the table, the Record or the tenant list, and cannot change or remove a row.
func TestTheResultWriterAppendsForAnyTenantAndCanReadAndChangeNothing(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	wr := testpg.ResultWriterLogin(t, admin, dsn)
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := wr.Exec(ctx(t), insertResult, id, at, "OK", 1, "OK", 1, 0, int64(1), at); err != nil {
			t.Fatalf("append for %s: %v", id, err)
		}
	}
	for _, q := range []string{
		`SELECT count(*) FROM record_verification_result`,
		`SELECT count(*) FROM tenant`,
		`SELECT count(*) FROM record_event`,
		`SELECT count(*) FROM record_chain_head`,
		`SELECT count(*) FROM signing_key`,
		`UPDATE tenant SET kill_switch = true`,
		`UPDATE record_verification_result SET chain_outcome = 'OK'`,
		`DELETE FROM record_verification_result`,
		`TRUNCATE record_verification_result`,
		`INSERT INTO record_chain_head (tenant_id, seq, hash) VALUES ('ten_a', 1, 'x')`,
	} {
		if _, err := wr.Exec(ctx(t), q); err == nil {
			t.Errorf("the result writer ran %q", q)
		}
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM record_verification_result`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("%d rows after the attacks (%v), want the writer's 2", n, err)
	}
	var killed bool
	if err := admin.QueryRow(ctx(t), `SELECT bool_or(kill_switch) FROM tenant`).Scan(&killed); err != nil || killed {
		t.Fatalf("the writer set a kill switch (%v, %v)", killed, err)
	}
}

// A2240: the stored malformed count is a part of the findings and only of a FINDINGS result; the default is none.
func TestTheMalformedCountIsAPartOfTheFindingsAndOnlyOfAFindingsResult(t *testing.T) {
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	wr := testpg.ResultWriterLogin(t, admin, dsn)
	at := stampOf()
	const withMalformed = `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, anchor_malformed, newest_anchor_seq, newest_anchor_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	seq := int64(2)
	good := [][]any{
		{"ten_a", at, "OK", 3, "FINDINGS", 2, 1, 1, &seq, at},
		{"ten_a", at, "OK", 3, "FINDINGS", 2, 2, 1, &seq, at},
		{"ten_a", at, "OK", 3, "FINDINGS", 1, 1, 0, nil, nil},
	}
	for i, args := range good {
		if _, err := wr.Exec(ctx(t), withMalformed, args...); err != nil {
			t.Errorf("good row %d refused: %v", i, err)
		}
	}
	bad := map[string][]any{
		"more malformed than findings": {"ten_a", at, "OK", 3, "FINDINGS", 2, 1, 2, &seq, at},
		"a negative malformed count":   {"ten_a", at, "OK", 3, "FINDINGS", 2, 1, -1, &seq, at},
		"malformed on an OK result":    {"ten_a", at, "OK", 3, "OK", 2, 0, 1, &seq, at},
		"malformed on an ERROR result": {"ten_a", at, "OK", 3, "ERROR", 0, 0, 1, nil, nil},
	}
	for name, args := range bad {
		if _, err := wr.Exec(ctx(t), withMalformed, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT anchor_malformed FROM record_verification_result ORDER BY id LIMIT 1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("stored malformed = %d (%v)", n, err)
	}
	// a row that names no malformed count has none (the default)
	if _, err := wr.Exec(ctx(t), insertResult, "ten_a", at, "OK", 1, "OK", 1, 0, int64(1), at); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx(t), `SELECT anchor_malformed FROM record_verification_result ORDER BY id DESC LIMIT 1`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("default malformed = %d (%v), want 0", n, err)
	}
}
