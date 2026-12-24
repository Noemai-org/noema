package main

// EVD-07: US-06 (silent success) through the parts the composition builds (REQ-EXE-005, REQ-EXE-006, REQ-VER-001; EC-E01; INV-04, INV-07, INV-19, AGENT-07, AGENT-08, AGENT-12), over the stack of
// rcv04_g2_partial_test.go: buildExecutionSide, completeVerifierSeam and the case read port, a migrated PostgreSQL and the synthetic case target's own binary. The fault is the shared
// fault plan of the story: the target commits the create and its answer is lost. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// us06Bind binds the create's grant to a GOVERNED setting of its capability, as Trust does (TRU-21; a grant with no binding is refused at E6b). What the stack already set or bound stays.
func us06Bind(t *testing.T, w *g2pWorld, grant string) {
	t.Helper()
	ctx := g2pCtx(t)
	conn, err := w.admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if w.count(t, `SELECT count(*) FROM capability_mode_config WHERE tenant_id = $1 AND capability_id = $2`, g2pTenant, bridge.CapCreateEscalationCase) == 0 {
		// Only the tenant's own admin login may change a setting; the stack made that login once and keeps its connection.
		var login string
		if err := conn.QueryRow(ctx, `SELECT login_role FROM tenant_login WHERE tenant_id = $1 AND emitter = 'admin'`, g2pTenant).Scan(&login); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, `SET SESSION AUTHORIZATION `+pgx.Identifier{login}.Sanitize()); err != nil {
			t.Fatal(err)
		}
		_, err := conn.Exec(ctx, `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_us06', $2)`, bridge.CapCreateEscalationCase, time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC))
		if _, reset := conn.Exec(ctx, `RESET SESSION AUTHORIZATION`); err != nil || reset != nil {
			t.Fatalf("seed the mode setting: %v, %v", err, reset)
		}
	}
	if _, err := w.trust.pool.Exec(ctx, `INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode)
		SELECT $1, $2, $3, '', 1, 'GOVERNED' WHERE NOT EXISTS (SELECT 1 FROM grant_mode_binding WHERE tenant_id = $1 AND grant_id = $2)`, g2pTenant, grant, bridge.CapCreateEscalationCase); err != nil {
		t.Fatalf("bind the grant to its mode setting: %v", err)
	}
}

// US-06: the receipt is OUTCOME_UNKNOWN, the verdict is ACHIEVED from a read by the idempotency key, and the create is dispatched once.
func TestEVD07US06ALostAnswerIsVerifiedByTheKeyAndTheCreateIsSentOnce(t *testing.T) {
	w := newG2PWorld(t)
	plan, err := os.ReadFile(filepath.Join(rcvRepoRoot(), "contracts", "fixtures", "valid", "fault-plan", "mock_case_commit_then_drop.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The hold before the target cuts the answer is shorter than the story's 3500 ms: the workflow test environment stops a run that blocks for 3 s of real time. What the caller sees is the same.
	short := bytes.Replace(plan, []byte(`"delay_ms": 3500`), []byte(`"delay_ms": 200`), 1)
	if bytes.Equal(short, plan) {
		t.Fatal("the shared fault plan no longer holds the answer for 3500 ms")
	}
	w.tg.bench(t, http.MethodPut, "/control/v1/fault-plan", short)
	grant, err := w.trust.issueCreate(g2pCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	us06Bind(t, w, grant)

	res := w.run(t, grant)

	if r := res.Create; r.State != "OUTCOME_UNKNOWN" || r.Attempt != 1 || r.Void != "" || r.Replayed || r.ExternalAck != "" {
		t.Fatalf("create run %+v; want one attempt whose lost answer is OUTCOME_UNKNOWN", r)
	}
	if got := res.Verdicts["create_escalation_case"]; got != workflows.VerdictAchieved {
		t.Fatalf("the create's verdict is %q, want ACHIEVED from the read by the key", got)
	}
	creates := 0
	for _, c := range w.tg.commands(t) {
		if c.Operation != "create_case" {
			continue
		}
		creates++
		if !c.Committed || c.FaultEffect == nil || *c.FaultEffect != "TIMEOUT_AFTER_COMMIT" {
			t.Errorf("create command %+v; want the committed one whose answer was withheld", c)
		}
	}
	if cases := len(w.tg.state(t).Cases); creates != 1 || cases != 1 {
		t.Errorf("the target received %d creates and holds %d cases; want one of each", creates, cases)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'DISPATCH_ATTEMPTED' AND body::text || COALESCE(payload::text, '') LIKE '%' || $2 || '%'`, g2pTenant, grant); n != 1 {
		t.Errorf("the Record holds %d dispatches of the create, want 1 (%v)", n, w.events(t))
	}
}
