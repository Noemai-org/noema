package db_test

// SEC-13 (DEBT-01 closure evidence), criterion 2 of the register's removal condition: a receipt reaches execution_receipt only through a verifier that
// holds a public key and cannot sign, with INSERT out of execution_rw's reach. REQ-AUD-006, REQ-EXE-004, INV-04. These tests read the catalog of the
// migrated test cluster, so a later migration that adds a second path into execution_receipt, or hands execution_rw a privilege, fails them.
// They pin a control EXE-08 built (migration 0013); they are not a new control. All identities are SYNTHETIC test roles (AGENT-25).

import (
	"strings"
	"testing"
)

// execution_rw holds no privilege on the receipt table or on the key table, and no route to a role that does.
func TestDebt01TheExecutionLoginHoldsNoPrivilegeOnReceiptsOrKeys(t *testing.T) {
	pool := migrated(t)
	for _, table := range []string{"execution_receipt", "signing_key"} {
		for _, priv := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			var has bool
			if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege('execution_rw', $1, $2)`, table, priv).Scan(&has); err != nil {
				t.Fatal(err)
			}
			if has {
				t.Fatalf("execution_rw holds %s on %s: a caller with that credential does not need the verifier (DEBT-01 criterion 2)", priv, table)
			}
		}
	}
	for _, owner := range []string{"noema_migrator"} {
		var member bool
		if err := pool.QueryRow(ctx(t), `SELECT pg_has_role('execution_rw', $1, 'USAGE')`, owner).Scan(&member); err != nil {
			t.Fatal(err)
		}
		if member {
			t.Fatalf("execution_rw can become %s, the owner of the receipt table and the verifier", owner)
		}
	}
}

// Exactly one function writes a receipt, it belongs to the migrator, and the verifying trigger fires always (even under session_replication_role = replica).
func TestDebt01ReceiptInsertIsTheOnlyWriterAndTheVerifierAlwaysFires(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `SELECT p.proname, p.prosecdef, pg_get_userbyid(p.proowner)
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname IN ('public', 'noema_sig') AND p.prokind = 'f' AND p.prosrc ~* 'insert\s+into\s+(public\.)?execution_receipt\M'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var writers []string
	for rows.Next() {
		var name, owner string
		var definer bool
		if err := rows.Scan(&name, &definer, &owner); err != nil {
			t.Fatal(err)
		}
		if !definer || owner != "noema_migrator" {
			t.Fatalf("%s writes execution_receipt but is not a SECURITY DEFINER function owned by noema_migrator (definer=%v, owner=%s)", name, definer, owner)
		}
		writers = append(writers, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(writers, ",") != "receipt_insert" {
		t.Fatalf("functions that insert into execution_receipt = %v, want exactly [receipt_insert]: a second path would skip the one verifier", writers)
	}
	var enabled string
	if err := pool.QueryRow(ctx(t), `SELECT t.tgenabled::text FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
		WHERE c.relname = 'execution_receipt' AND t.tgname = 'execution_receipt_verify' AND NOT t.tgisinternal`).Scan(&enabled); err != nil {
		t.Fatalf("the verifying trigger is missing from execution_receipt: %v", err)
	}
	if enabled != "A" {
		t.Fatalf("execution_receipt_verify tgenabled = %q, want A (ENABLE ALWAYS)", enabled)
	}
}
