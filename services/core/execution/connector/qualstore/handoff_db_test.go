package qualstore_test

// EXE-18 (A1889; REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-34; SYNTHETIC): the qualification table (migration 0050) stores a 1.2 record as it is signed, and the reader hands its statement to the gate.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func TestTheTableKeepsTheSafetyStatementAndTheNewestRecordDecides(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(deadline(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := admin.Exec(deadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'ten_a')`); err != nil {
		t.Fatal(err)
	}
	s, v := ring(t)
	ops := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	reader := &qualstore.Reader{Pool: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a"), Verifier: v}
	gate := func(qualifiedAt string, passed bool) connector.Verdict {
		t.Helper()
		r := record(contracts.ConnectorQualificationRecordV1TierC, "x-conn", connector.HandoffCommand)
		r.SchemaVersion, r.QualifiedAt, r.SafetyChecksPassed = "1.2", contracts.CommonV1Timestamp(qualifiedAt), &passed
		raw, err := s.Seal(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ops.Exec(deadline(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
			t.Fatalf("provision: %v", err)
		}
		q, err := reader.Qualification(deadline(t), "ten_a", "x-conn", connector.HandoffCommand)
		if err != nil || q == nil {
			t.Fatalf("read: %+v %v", q, err)
		}
		return connector.GateHandoff(q, time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC))
	}
	if v := gate("2026-12-05T08:00:00Z", true); v.Action != connector.ActionDispatch {
		t.Fatalf("a stored record whose safety checks passed: %+v", v)
	}
	if v := gate("2026-12-05T08:30:00Z", false); v.Reason != connector.ReasonHandoffUnqualified {
		t.Fatalf("a newer record whose safety check failed: %+v, want no fallback to the older one", v)
	}
}
