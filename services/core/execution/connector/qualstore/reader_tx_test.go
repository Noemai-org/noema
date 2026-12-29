package qualstore_test

// EXE-16 (REQ-EXE-010; INV-03, INV-34; SYNTHETIC): the spend's read is made in the spend's own transaction, by the reader's rules, and never on another connection.

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func TestQualificationInReadsInTheCallersTransaction(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(deadline(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := admin.Exec(deadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'ten_a')`); err != nil {
		t.Fatal(err)
	}
	s, v := ring(t)
	ops := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	provision := func(r contracts.ConnectorQualificationRecordV1) {
		t.Helper()
		raw, err := s.Seal(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ops.Exec(deadline(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
			t.Fatalf("provision: %v", err)
		}
	}
	provision(record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd"))
	exec := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")
	r := &qualstore.Reader{Pool: exec, Verifier: v}
	tx, err := exec.BeginTx(deadline(t), pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(deadline(t)) }()
	in := func(want connector.Tier) {
		t.Helper()
		if q, err := r.QualificationIn(deadline(t), tx, "ten_a", "x-conn", "x.cmd"); err != nil || q == nil || q.Tier != want {
			t.Fatalf("in the transaction: %+v, %v; want tier %s", q, err, want)
		}
	}
	in(connector.TierA)
	newer := record(contracts.ConnectorQualificationRecordV1TierC, "x-conn", "x.cmd")
	newer.QualifiedAt, newer.ValidUntil = "2026-12-05T09:00:00Z", "2026-12-05T11:00:00Z"
	provision(newer)
	if q, err := r.Qualification(deadline(t), "ten_a", "x-conn", "x.cmd"); err != nil || q == nil || q.Tier != connector.TierC {
		t.Fatalf("outside it: %+v, %v; want the newer tier C", q, err)
	}
	in(connector.TierA) // the transaction's own snapshot
	if _, err := r.QualificationIn(deadline(t), nil, "ten_a", "x-conn", "x.cmd"); err == nil {
		t.Error("a read with no transaction was answered")
	}
}
