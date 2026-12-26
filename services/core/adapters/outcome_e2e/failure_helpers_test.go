package outcomee2e_test

// PLT-12 (REQ-TST-007, REQ-TST-008, REQ-OPS-002): helpers of the named failure tests and the drills. Every fault here is the real component's own: a database login that cannot
// connect, a table lock that stalls the Record, the target's FaultPlan, a credential the target refuses. Nothing is a stub that returns an error. SYNTHETIC (AGENT-25).

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// issueCreateFor is issueCreate for a grant on another transaction, so that several writes are independent of one another (each has its own idempotency key and its own case).
func (s *trustStandIn) issueCreateFor(ctx context.Context, ref string) (string, error) {
	s.mu.Lock()
	s.n++
	n := s.n
	s.mu.Unlock()
	params := map[string]any{"transaction_ref": ref, "reason_code": reasonCode, "created_by_intent": intentRef, "epoch": int64(1)}
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		return "", err
	}
	now := s.clk.Now()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_us%04d", n), DecisionID: "dec_us06", PrincipalID: principal, IntentHash: hash(1),
		CapabilityID: capCreate, TargetRef: ref, ParamsHash: paramsHash, EvidenceSetHash: hash(2), PlanHash: hash(3), PlanStep: int64(n),
		PolicyVersion: policyScope + "@1.0", PackVersion: "fintech@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_ab1%04d", n), SingleUse: true, TenantID: tenant, CorrelationID: correlation}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", err
	}
	sig, err := s.keys.SignWith(execKeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		return "", err
	}
	if err := testpg.AdmitIntent(ctx, s.admin, tenant, correlation, g.IntentHash); err != nil { // a grant whose case has no stored intent is not spent (INP-01)
		return "", fmt.Errorf("store intent: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa') ON CONFLICT (decision_id) DO NOTHING`, g.DecisionID, tenant, testpg.DecisionDocJSON(g.DecisionID, tenant, g.IntentHash, g.PolicyVersion, g.CorrelationID)); err != nil {
		return "", fmt.Errorf("store decision: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, tenant, g.DecisionID, g.Nonce, string(canon), policyScope, g.ExpiresAt, execKeyID, sig); err != nil {
		return "", fmt.Errorf("store grant: %w", err)
	}
	s.mu.Lock()
	s.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: g.PlanStep, CapabilityID: g.CapabilityID, Registered: true, AdapterExists: true, Params: params,
		KeyFields: controller.KeyFields{SubjectRef: ref, LogicalAction: "ESCALATE_CASE", ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"},
		TimeoutMS: dispatchMS}
	s.mu.Unlock()
	return g.GrantID, nil
}

// totalCreates is every create the target received and every create it committed, whatever the key: the target's own count of effects.
func (s *stack) totalCreates(t *testing.T) (received, committed int) {
	t.Helper()
	for _, c := range s.bench.commands(t) {
		if c.Operation == "create_case" {
			received++
			if c.Committed {
				committed++
			}
		}
	}
	return received, committed
}

// eventCounts is the number of Record events of each type the tenant's chain holds.
func (s *stack) eventCounts(t *testing.T) map[string]int {
	t.Helper()
	m := map[string]int{}
	for _, e := range s.eventTypes(t) {
		m[e]++
	}
	return m
}

// wantEvents fails unless the chain holds exactly the listed counts of the listed types (types not listed are not checked).
func wantEvents(t *testing.T, when string, got map[string]int, want map[string]int) {
	t.Helper()
	var bad []string
	for typ, n := range want {
		if got[typ] != n {
			bad = append(bad, fmt.Sprintf("%s=%d want %d", typ, got[typ], n))
		}
	}
	if len(bad) > 0 {
		t.Fatalf("%s: Record events %s (all: %v)", when, strings.Join(bad, ", "), got)
	}
}

// cutLogin makes the database refuse the login role the way a failed or unreachable database does to that caller: the role may not log in and every session it holds is ended.
// The returned function lets it in again. It is the real server's refusal, not an injected error.
func (s *stack) cutLogin(t *testing.T, role string) (restore func()) {
	t.Helper()
	q := pgx.Identifier{role}.Sanitize()
	if _, err := s.admin.Exec(bg(t), `ALTER ROLE `+q+` NOLOGIN`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.admin.Exec(bg(t), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = $1`, role); err != nil {
		t.Fatal(err)
	}
	restored := false
	restore = func() {
		if restored {
			return
		}
		restored = true
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := s.admin.Exec(c, `ALTER ROLE `+q+` LOGIN`); err != nil {
			t.Errorf("let %s log in again: %v", role, err)
		}
	}
	t.Cleanup(restore)
	return restore
}

// stallRecord stalls every append to the Record, the way a Record store that has stopped answering does: another session holds the table's strongest lock. The returned function
// ends the stall.
func (s *stack) stallRecord(t *testing.T) (release func()) {
	t.Helper()
	conn, err := s.admin.Acquire(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(bg(t))
	if err != nil {
		conn.Release()
		t.Fatal(err)
	}
	if _, err := tx.Exec(bg(t), `LOCK TABLE record_event IN ACCESS EXCLUSIVE MODE`); err != nil {
		_ = tx.Rollback(bg(t))
		conn.Release()
		t.Fatal(err)
	}
	released := false
	release = func() {
		if released {
			return
		}
		released = true
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = tx.Rollback(c)
		conn.Release()
	}
	t.Cleanup(release)
	return release
}

// swappedCase is the case client of the core with one switch: while revoked, it sends every call with a credential the target does not know (the other client), as a core
// would after its credential was revoked at the target. The target's refusal is real: mock-case answers 401 to a credential it does not hold.
type swappedCase struct {
	good, revokedClient adapters.Case
	revoked             func() bool
}

func (c swappedCase) pick() adapters.Case {
	if c.revoked() {
		return c.revokedClient
	}
	return c.good
}
func (c swappedCase) CreateCase(ctx context.Context, in adapters.CreateCaseInput) adapters.WriteResult {
	return c.pick().CreateCase(ctx, in)
}
func (c swappedCase) RouteCase(ctx context.Context, in adapters.RouteCaseInput) adapters.WriteResult {
	return c.pick().RouteCase(ctx, in)
}
func (c swappedCase) GetCase(ctx context.Context, tenantID, caseID string) (adapters.CaseRecord, error) {
	return c.pick().GetCase(ctx, tenantID, caseID)
}
func (c swappedCase) FindCases(ctx context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	return c.pick().FindCases(ctx, q)
}

var _ adapters.Case = swappedCase{}

// wallNow and wallSince are the real time, read through platform/clock as every core file must (INV-21), for the one thing these tests measure in real time: how long a recovery took.
// Every decision in the stack under test is made on the simulated clock.
func wallNow() time.Time { return clock.System{}.Now() }

func wallSince(start time.Time) time.Duration { return wallNow().Sub(start) }

// withCase is a copy of the controller whose revalidation and dispatch go through the case client c. The path is the
// one stack_test.go builds (casePath). These tests write no record, so it has no client for records.
func withCase(t testing.TB, ctl *controller.Controller, clk clock.Clock, c adapters.Case) controller.Controller {
	t.Helper()
	out := *ctl
	out.Out, out.Reval = casePath(t, c, nil, clk)
	return out
}
