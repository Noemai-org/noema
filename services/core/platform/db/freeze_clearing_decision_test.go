package db_test

// EXE-06 (A799, A802; REQ-RES-002; INV-11, INV-12, INV-20), migration 0045: the tenant's admin emitter login reads, through freeze_clearing_decision_t, the outcome, the correlation and the
// freeze row ID of a decision of its own tenant, and nothing else. Another tenant's decision is the same answer as no decision, and a login that is not an admin login is refused.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func TestTheAdminLoginReadsOnlyTheFreezeFactsOfItsOwnTenantsDecision(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	withFreeze := strings.Replace(decisionRow("dec_A1", "ten_a", "ESCALATE"), "jsonb_build_object('decision_id',", "jsonb_build_object('freeze_event_id', 'recev_1001', 'decision_id',", 1)
	if _, err := admin.Exec(ctx(t), withFreeze); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), decisionRow("dec_B1", "ten_b", "ALLOW")); err != nil {
		t.Fatal(err)
	}
	ctl := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	var outcome, corr, freeze *string
	if err := ctl.QueryRow(ctx(t), `SELECT outcome, correlation_id, freeze_event_id FROM freeze_clearing_decision_t('dec_A1')`).Scan(&outcome, &corr, &freeze); err != nil || outcome == nil || *outcome != "ESCALATE" || freeze == nil || *freeze != "recev_1001" {
		t.Fatalf("own tenant's decision: %v %v %v, %v", outcome, corr, freeze, err)
	}
	rows, err := ctl.Query(ctx(t), `SELECT outcome FROM freeze_clearing_decision_t('dec_B1')`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Error("another tenant's decision was returned")
	}
	rows.Close()
	if _, err := ctl.Exec(ctx(t), `SELECT decision_id FROM decision_record`); err == nil {
		t.Error("the admin login can read decision_record directly: it must read only through the function")
	}
	other := testpg.EmitterLogin(t, admin, dsn, "ten_a", "core-edge")
	if _, err := other.Exec(ctx(t), `SELECT * FROM freeze_clearing_decision_t('dec_A1')`); err == nil {
		t.Error("a login that is not an admin login was served")
	}
}
