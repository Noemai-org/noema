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
func debt01Violations(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var out []string
	for _, table := range []string{"execution_receipt", "signing_key"} {
		for _, priv := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			var has bool
			if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege('execution_rw', $1, $2)`, table, priv).Scan(&has); err != nil {
				t.Fatal(err)
			}
			if has {
				out = append(out, fmt.Sprintf("execution_rw holds %s on %s", priv, table))
			}
		}
	}
	var member bool
	if err := pool.QueryRow(ctx(t), `SELECT pg_has_role('execution_rw', 'noema_migrator', 'USAGE')`).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if member {
		out = append(out, "execution_rw can become noema_migrator")
	}
	rows, err := pool.Query(ctx(t), `SELECT p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname IN ('public', 'noema_sig') AND p.prokind = 'f' AND p.prosrc ~* 'insert\s+into\s+(public\.)?execution_receipt\M'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var writers []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		writers = append(writers, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(writers, ",") != "receipt_insert" {
		out = append(out, fmt.Sprintf("functions that insert into execution_receipt = %v", writers))
	}
	var enabled string
	if err := pool.QueryRow(ctx(t), `SELECT t.tgenabled::text FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
		WHERE c.relname = 'execution_receipt' AND t.tgname = 'execution_receipt_verify' AND NOT t.tgisinternal`).Scan(&enabled); err != nil {
		out = append(out, "the verifying trigger is missing from execution_receipt")
	} else if enabled != "A" {
		out = append(out, fmt.Sprintf("execution_receipt_verify tgenabled = %q", enabled))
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
