package main

// RCV-06, A1434 gap 3 (REQ-RCV-003, REQ-STM-001; INV-07): the composition's recovery pass takes up a run stopped in RECOVERING or EVALUATING. The reader is built over
// recoveryStates, the set the composition passes to it, on real PostgreSQL with the tenant's own orchestrator login; a terminal run is never taken up. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/recoverypg"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/recovery"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

// rsNoAllow answers no recorded ALLOW: the candidate then carries no decision, which is enough to see which rows the pass takes up.
type rsNoAllow struct{}

func (rsNoAllow) AllowOf(context.Context, string, string) (orchestrator.Decision, error) {
	return orchestrator.Decision{}, trustport.ErrNoRecord
}

func TestRCV06A1434TheRecoveryPassTakesUpRunsInRecoveringAndEvaluating(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	const tenant = "ten_rs"
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, tenant); err != nil {
		t.Fatal(err)
	}
	seed := map[string]string{
		"inv_rs1": "PLANNED", "inv_rs2": "EXECUTING", "inv_rs3": "AWAITING_VERIFICATION", "inv_rs4": "RECOVERING", "inv_rs5": "EVALUATING",
		"inv_rs6": "COMPLETED", "inv_rs7": "ESCALATED", "inv_rs8": "ESCALATING",
	}
	for inv, state := range seed {
		sfx := inv[len(inv)-3:]
		if _, err := admin.Exec(ctx, `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
			VALUES ($1, $2, $3, $4, 'RECEIVED', 0, 'usr_01', $5, 'ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`, tenant, inv, "recev_"+sfx, "corr_"+sfx, string(session.RoleEndUser)); err != nil {
			t.Fatal(err)
		}
		// The states are planted, not reached: the guard of 0093 would rightly refuse an ESCALATED with no verified handoff, and how a state is reached is not this test's question.
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE investigation SET state = $3, state_version = 1, updated_at = now() - interval '10 minutes' WHERE tenant_id = $1 AND investigation_id = $2`,
			tenant, inv, state); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	pool := testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", tenant)
	reader, err := recoverypg.New(map[string]*pgxpool.Pool{tenant: pool}, rsNoAllow{}, recoveryStates, 20*time.Second)
	if err != nil {
		t.Fatalf("the reader over the composition's recovery states: %v", err)
	}
	got, err := reader.Idle(ctx, tenant, 60000, 50, recovery.Place{})
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, c := range got {
		listed = append(listed, c.Investigation.ID+"="+string(c.Investigation.State))
	}
	sort.Strings(listed)
	want := []string{"inv_rs1=PLANNED", "inv_rs2=EXECUTING", "inv_rs3=AWAITING_VERIFICATION", "inv_rs4=RECOVERING", "inv_rs5=EVALUATING"}
	if len(listed) != len(want) {
		t.Fatalf("the recovery pass takes up %v; want %v (RECOVERING and EVALUATING are taken up, a terminal or handed-off run never is)", listed, want)
	}
	for i := range want {
		if listed[i] != want[i] {
			t.Fatalf("the recovery pass takes up %v; want %v", listed, want)
		}
	}
}
