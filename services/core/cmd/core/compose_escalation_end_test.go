package main

// RCV-06, gap 4 (A1434, A1438; REQ-STM-001, REQ-STM-002; INV-12, INV-30, AGENT-21; SYNTHETIC): the end of an escalation case moves its investigation from ESCALATING to ESCALATED through the
// orchestrator's own store on a real, migrated PostgreSQL, as the tenant's orchestrator login. The Record gains one INVESTIGATION_STATE_CHANGED with its existing payload and no member about the
// case. A second end writes nothing; an investigation that is not the case's, or not ESCALATING, is not moved.

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const endTenant = "ten_aa"

type endWorld struct {
	admin *pgxpool.Pool
	ends  escalationEnds
}

func newEndWorld(t *testing.T) *endWorld {
	t.Helper()
	ctx := endCtx(t)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A')`, endTenant); err != nil {
		t.Fatal(err)
	}
	clk := clock.System{}
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, admin, "escalation_end", nil, "core-workflows")}
	pool := testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", endTenant)
	rec := &orchestratorRecorder{stores: map[string]*investigations.Store{endTenant: {Pool: pool, Appender: app, Inputs: noInputs{}}}, pools: map[string]*pgxpool.Pool{endTenant: pool}}
	ends, err := newEscalationEnds(rec)
	if err != nil {
		t.Fatal(err)
	}
	return &endWorld{admin: admin, ends: ends}
}

// seed plants an investigation of the case's correlation in the given state, as the run's own moves leave it (SYNTHETIC).
func (w *endWorld) seed(t *testing.T, inv, corr, state string) {
	ref := "recev_ESC" + inv[len(inv)-4:]
	t.Helper()
	if _, err := w.admin.Exec(endCtx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		VALUES ($1, $2, $4, $3, 'RECEIVED', 0, 'usr_01', $5, 'ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`, endTenant, inv, corr, ref, string(session.RoleEndUser)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(endCtx(t), `UPDATE investigation SET state = $1, state_version = 1 WHERE tenant_id = $2 AND investigation_id = $3`, state, endTenant, inv); err != nil {
		t.Fatal(err)
	}
}

func (w *endWorld) state(t *testing.T, inv string) (string, int64) {
	t.Helper()
	var s string
	var v int64
	if err := w.admin.QueryRow(endCtx(t), `SELECT state, state_version FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, endTenant, inv).Scan(&s, &v); err != nil {
		t.Fatal(err)
	}
	return s, v
}

func (w *endWorld) changes(t *testing.T, inv string) []map[string]any {
	t.Helper()
	rows, err := w.admin.Query(endCtx(t), `SELECT payload::text FROM record_event WHERE tenant_id = $1 AND event_type = 'INVESTIGATION_STATE_CHANGED' AND object_ref = $2 ORDER BY seq`, endTenant, inv)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var raw string
		var m map[string]any
		if err := rows.Scan(&raw); err != nil || json.Unmarshal([]byte(raw), &m) != nil {
			t.Fatalf("payload %q: %v", raw, err)
		}
		out = append(out, m)
	}
	return out
}

// noInputs stands for the store's input check, which only Start uses; the end never starts an investigation.
type noInputs struct{}

func (noInputs) Confirm(context.Context, orchestrator.Session, string, string) error {
	return errors.New("synthetic: the end never starts an investigation")
}

func endCtx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestA1434TheEndOfACaseMovesItsInvestigationToEscalatedOnceWithTheExistingPayload(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", "corr_esc0001", "ESCALATING")
	req := workflows.EndRequest{TenantID: endTenant, CorrelationID: "corr_esc0001", InvestigationID: "inv_esc0001"}
	if moved, err := w.ends.EndEscalation(endCtx(t), req); err != nil || !moved {
		t.Fatalf("moved %v, %v; want moved", moved, err)
	}
	if s, v := w.state(t, "inv_esc0001"); s != "ESCALATED" || v != 2 {
		t.Fatalf("state %s at %d; want ESCALATED at 2", s, v)
	}
	want := []map[string]any{{"investigation_id": "inv_esc0001", "from": "ESCALATING", "to": "ESCALATED", "from_version": float64(1), "to_version": float64(2)}}
	if got := w.changes(t, "inv_esc0001"); !reflect.DeepEqual(got, want) {
		t.Fatalf("INVESTIGATION_STATE_CHANGED %v; want exactly %v (no member about the case, A1438)", got, want)
	}
	// A second end (a replayed activity) finds the investigation ended and writes nothing.
	if moved, err := w.ends.EndEscalation(endCtx(t), req); err != nil || moved {
		t.Fatalf("second end: moved %v, %v; want nothing moved", moved, err)
	}
	if n := len(w.changes(t, "inv_esc0001")); n != 1 {
		t.Fatalf("%d state changes after a second end; want 1", n)
	}
}

func TestA1434AnEndOfAnotherCaseOrOfAnInvestigationNotEscalatingMovesNothing(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", "corr_esc0001", "ESCALATING")
	w.seed(t, "inv_esc0002", "corr_esc0002", "WAITING")
	if _, err := w.ends.EndEscalation(endCtx(t), workflows.EndRequest{TenantID: endTenant, CorrelationID: "corr_esc0002", InvestigationID: "inv_esc0001"}); !errors.Is(err, ErrEscalationEnd) {
		t.Fatalf("another correlation's investigation: %v; want ErrEscalationEnd", err)
	}
	if _, err := w.ends.EndEscalation(endCtx(t), workflows.EndRequest{TenantID: "ten_zz", CorrelationID: "corr_esc0001", InvestigationID: "inv_esc0001"}); !errors.Is(err, ErrEscalationEnd) {
		t.Fatalf("a tenant with no store: %v; want ErrEscalationEnd", err)
	}
	if moved, err := w.ends.EndEscalation(endCtx(t), workflows.EndRequest{TenantID: endTenant, CorrelationID: "corr_esc0002", InvestigationID: "inv_esc0002"}); err != nil || moved {
		t.Fatalf("an investigation that is WAITING: moved %v, %v; want nothing moved", moved, err)
	}
	for inv, st := range map[string]string{"inv_esc0001": "ESCALATING", "inv_esc0002": "WAITING"} {
		if s, _ := w.state(t, inv); s != st || len(w.changes(t, inv)) != 0 {
			t.Errorf("%s is %s with %d changes; want %s and none", inv, s, len(w.changes(t, inv)), st)
		}
	}
}
