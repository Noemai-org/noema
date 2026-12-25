package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const (
	tenant        = "ten_aa"
	principal     = "usr_100"
	correlation   = "corr_g2case1"
	txRef         = "TX1"
	reasonCode    = "CUSTOMER_DISPUTE_UNRECOGNIZED"
	intentRef     = "int_demo01"
	plannedQueue  = "DISPUTES"
	keyID         = "trust.ed25519.1" // Trust's key ID: the stand-in signs grants the way Trust does (SEC-20)
	policyScope   = "pol_escalate"
	dispatchMS    = 5000
	activityLimit = 30 * time.Second
)

// tickClock moves forward by one millisecond on every read: a synthetic clock (AGENT-25), so a run is ordered and
// reproducible.
type tickClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *tickClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Millisecond)
	return c.now
}

// trustStandIn plays the parts of Trust and the planner that are not built: it signs grants with a synthetic key,
// stores them as the trust_rw role would, and answers the controller's Binder reads from the plan it recorded. It is a
// test fixture. It decides nothing about policy and no code outside tests uses it.
type trustStandIn struct {
	admin *pgxpool.Pool // stores the intent a grant is for
	mu    sync.Mutex
	pool  *pgxpool.Pool // runs as trust_rw
	keys  *sigtest.Ring
	clk   *tickClock
	led   *ledger.Ledger
	plans map[string]controller.PlanStep
	n     int

	policyChanged atomic.Bool
}

var (
	_ controller.Binder          = (*trustStandIn)(nil)
	_ workflows.RouteGrantIssuer = (*trustStandIn)(nil)
)

func (s *trustStandIn) LatestIntentHash(_ context.Context, g controller.Grant) (string, error) {
	return g.IntentHash, nil
}

// ActivePolicyVersion implements controller.Binder: this stand-in's policy is always at the version its grants name.
func (s *trustStandIn) ActivePolicyVersion(_ context.Context, g controller.Grant) (string, error) {
	return g.PolicyVersion, nil
}

func (s *trustStandIn) DecisionStillAllowed(context.Context, controller.Grant) (bool, error) {
	return !s.policyChanged.Load(), nil // S11: a policy publish after issue makes the decision's policy version no longer active
}
func (s *trustStandIn) Plan(_ context.Context, g controller.Grant) (controller.PlanStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[g.GrantID]
	if !ok {
		return controller.PlanStep{}, fmt.Errorf("no plan recorded for %s", g.GrantID)
	}
	return p, nil
}
func (s *trustStandIn) WritesEnabled(ctx context.Context, tenantID string) (bool, error) {
	return s.led.WritesEnabled(ctx, tenantID)
}

func hash(n int) string { return fmt.Sprintf("sha256:%064x", n) }

// issue signs and stores one grant for a plan step.
func (s *trustStandIn) issue(ctx context.Context, capability, target string, params map[string]any, fields controller.KeyFields, versions []controller.TargetVersion, conditional bool) (string, error) {
	s.mu.Lock()
	s.n++
	n := s.n
	s.mu.Unlock()
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		return "", err
	}
	now := s.clk.Now()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_g2%04d", n), DecisionID: "dec_g2case", PrincipalID: principal, IntentHash: hash(1),
		CapabilityID: capability, TargetRef: target, ParamsHash: paramsHash, EvidenceSetHash: hash(2), PlanHash: hash(3), PlanStep: int64(n), TargetVersions: versions,
		PolicyVersion: policyScope + "@1.0", PackVersion: "fintech@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_ab2%04d", n), SingleUse: true, TenantID: tenant, CorrelationID: correlation}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", err
	}
	sig, err := s.keys.SignWith(keyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		return "", err
	}
	if err := testpg.AdmitIntent(ctx, s.admin, tenant, correlation, g.IntentHash); err != nil {
		return "", fmt.Errorf("store intent: %w", err)
	}
	// A grant exists only for a recorded ALLOW decision of its tenant (migration 0012): record the decision first.
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa') ON CONFLICT (decision_id) DO NOTHING`, g.DecisionID, tenant, testpg.DecisionDocJSON(g.DecisionID, tenant, g.IntentHash, g.PolicyVersion, g.CorrelationID)); err != nil {
		return "", fmt.Errorf("store decision: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, tenant, g.DecisionID, g.Nonce, string(canon), policyScope, g.ExpiresAt, keyID, sig); err != nil {
		return "", fmt.Errorf("store grant: %w", err)
	}
	s.mu.Lock()
	s.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: g.PlanStep, CapabilityID: capability, Registered: true, AdapterExists: true,
		Params: params, KeyFields: fields, TimeoutMS: dispatchMS, Conditional: conditional}
	s.mu.Unlock()
	return g.GrantID, nil
}

// IssueCreate issues the grant for create_escalation_case: no expected version (there is no case yet).
func (s *trustStandIn) IssueCreate(ctx context.Context) (string, error) {
	params := map[string]any{"transaction_ref": txRef, "reason_code": reasonCode, "created_by_intent": intentRef, "epoch": int64(1)}
	return s.issue(ctx, capCreate, txRef, params,
		controller.KeyFields{SubjectRef: txRef, LogicalAction: "ESCALATE_CASE", ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"}, nil, false)
}

// IssueRouteGrant implements workflows.RouteGrantIssuer. The grant's target is the transaction, as on the live path; the case is the plan's case_id and the version the
// write is conditional on is read at revalidation (A1315).
func (s *trustStandIn) IssueRouteGrant(ctx context.Context, req workflows.RouteGrantRequest) (string, error) {
	params := map[string]any{"owner_queue": req.PlannedQueue, "case_id": req.CaseID}
	return s.issue(ctx, capRoute, txRef, params,
		controller.KeyFields{SubjectRef: txRef, LogicalAction: "ROUTE_CASE", ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"}, nil, true)
}

// stack is the core's side of the first end-to-end case, wired as the production code is wired, around a real mock-case.
type stack struct {
	admin *pgxpool.Pool
	dsn   string
	exec  *pgxpool.Pool
	led   *ledger.Ledger
	ctl   *controller.Controller
	trust *trustStandIn
	cases *synthetic_tushe.CaseClient
	acts  *workflows.EscalateActivities
	clk   *tickClock
}

func newStack(t *testing.T, mc mockCase) *stack {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	bg, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := db.Migrate(bg, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(bg, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic bank A')`, tenant); err != nil {
		t.Fatal(err)
	}
	exec := testpg.TenantLogin(t, admin, dsn, "execution_rw", tenant) // the tenant's own logins (DEBT-04)
	trustPool := testpg.TenantLogin(t, admin, dsn, "trust_rw", tenant)

	clk := &tickClock{now: time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)} // SYNTHETIC
	gen := ids.New(clk, nil)
	keys := sigtest.Synthetic("e2e", keyID)
	led := &ledger.Ledger{Pool: exec, Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen}, RollbackTimeout: time.Minute, SerializationAttempts: 3}
	cases, err := synthetic_tushe.NewCaseClient(mc.URL, mc.TokenFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	trust := &trustStandIn{admin: admin, pool: trustPool, keys: keys, clk: clk, led: led, plans: map[string]controller.PlanStep{}}
	// One SYNTHETIC key for every stack of the package, so that two runs of the same decision sign the same bytes (the proposer-swap test compares them).
	ring, err := signingtest.RingAt(t.TempDir(), "e2e", 1)
	if err != nil {
		t.Fatal(err)
	}
	signingtest.Register(t, admin, ring)
	led.Rec.Signers = recordsig.All(t, admin, "e2e", map[string]chain.Signer{"core-execution": ring})
	out, reval := casePath(t, cases, clk)
	ctl := &controller.Controller{Clock: clk, Keys: keys.Authoriser(), Receipts: ring, Grants: led, Bind: trust, Reval: reval,
		Ledger: led, Out: out, IDs: gen}
	return &stack{admin: admin, dsn: dsn, exec: exec, led: led, ctl: ctl, trust: trust, cases: cases, clk: clk,
		acts: &workflows.EscalateActivities{Executor: bridge.GrantExecutor{Controller: ctl}, Reader: bridge.CaseReadBack{Case: cases}, Issuer: trust}}
}

// reader is the tenant's record_read login, for reconstruction and verification tests (US-01, US-06): it reads the tenant's own
// chain through record_read_chain_t and can reach nothing else on the Record (DEBT-04). Pass it to reconstruct.Build.
func (s *stack) reader(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testpg.TenantLogin(t, s.admin, s.dsn, "record_read", tenant)
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// After is not used by this test clock: a test that waits on it is wrong, so it says so.
func (c *tickClock) After(time.Duration) <-chan time.Time {
	panic("synthetic clock: After is not used here")
}
