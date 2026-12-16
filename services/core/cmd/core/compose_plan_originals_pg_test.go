package main

// GW1 (A1338; REQ-TRU-014, REQ-VER-004, REQ-DATA-001; INV-11, INV-12): the original write of a remedy is read back from the plan inputs Trust stored with the decision, on the tenant's own Execution login,
// over a real, migrated PostgreSQL: the five facts Trust writes are the five the wrapper reads, a tenant sees only its own, and a row that lacks a member is "no original", never a guess. SYNTHETIC data.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestThePlanInputsCarryTheOriginalWriteToTheWrapperOnTheTenantsOwnLogin(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	for n, id := range []string{"dec_whole", "dec_partial"} {
		if _, err := admin.Exec(ctx, fmt.Sprintf(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
			VALUES ('%s', 'ten_a', jsonb_build_object('decision_id', '%s', 'tenant_id', 'ten_a', 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:%064d', '[]', 'k1', 'aa')`, id, id, n+1)); err != nil {
			t.Fatal(err)
		}
	}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")
	whole := fmt.Sprintf(`{%q:"12500",%q:"idk_v1_%s",%q:"corr_abc123",%q:"zz.cap.original",%q:"zz.thing:one"}`,
		intake.OriginalMagnitudeFact, intake.OriginalKeyFact, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", intake.OriginalCorrelationFact, intake.OriginalCapabilityFact, intake.OriginalTargetRefFact)
	partial := fmt.Sprintf(`{%q:"12500"}`, intake.OriginalMagnitudeFact)
	for id, facts := range map[string]string{"dec_whole": whole, "dec_partial": partial} {
		if _, err := trust.Exec(ctx, `INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts, sla_phase) VALUES ('ten_a', $1, '["zz.cap.original"]'::jsonb, '{}'::jsonb, $2::jsonb, 'RUNNING')`, id, facts); err != nil {
			t.Fatalf("Trust stores the plan inputs of %s: %v", id, err)
		}
	}
	own := planOriginals{Pool: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")}
	o, ok, err := own.Original(ctx, "ten_a", "dec_whole")
	if err != nil || !ok || o.Magnitude != 12500 || o.CorrelationID != "corr_abc123" || o.Capability != "zz.cap.original" || o.TargetRef != "zz.thing:one" || o.Key[:7] != "idk_v1_" {
		t.Fatalf("the whole original: %+v %v %v", o, ok, err)
	}
	if _, ok, err := own.Original(ctx, "ten_a", "dec_partial"); err != nil || ok {
		t.Fatalf("a row that names only a magnitude is no original: %v %v", ok, err)
	}
	if _, ok, err := own.Original(ctx, "ten_a", "dec_absent"); err != nil || ok {
		t.Fatalf("a decision with no plan inputs is no original: %v %v", ok, err)
	}
	other := planOriginals{Pool: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_b")}
	if _, ok, err := other.Original(ctx, "ten_a", "dec_whole"); err != nil || ok {
		t.Fatalf("another tenant's login must not see the row: %v %v", ok, err)
	}
}
