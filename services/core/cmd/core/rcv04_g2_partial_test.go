package main

// RCV-04, ruling A1550 option 1b (REQ-RCV-005; INV-07, INV-30, AGENT-08): a G2 partial failure ends in an escalation, never in a silent partial state. The escalation case runs in
// evidence mode in the Temporal SDK's test environment: the create and the evidence writes are ACHIEVED, the target's own FaultPlan answers the route with a 503 before it commits, and Outcome
// verifies the route NOT ACHIEVED by its key. The case stops there: the investigation moves ESCALATING to ESCALATED once, nothing is spent or dispatched after the route's verdict, and no
// compensating write reaches the target (the safer reading of A1550: no compensation in the POC).
// Real: a migrated PostgreSQL with the tenant's own login per power role; the synthetic case target's own binary over its own database, faulted by its own FaultPlan (AGENT-12); the Execution
// side as buildExecutionSide composes it (the Controller, the store binder over the tenant's execution login, the receipt ring) over the case Site casesource builds; the case read-back
// casesource builds; the Outcome verifier as completeVerifierSeam builds it from its settings, asked through grantVerifier as the worker asks it; the investigation's end through
// newEscalationEnds over the orchestrator's own store; the workflow EscalateCase itself. A stand-in plays Trust and the planner (it signs and records each grant and its ALLOW decision as
// trust_rw would, and answers the plan reads), as in execution/e2e: Trust's step decision is not under test here. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const (
	g2pTenant      = "ten_aa"
	g2pPrincipal   = "usr_100"
	g2pCorr        = "corr_g2partial1"
	g2pInv         = "inv_g2p0001"
	g2pIntent      = "int_synth01" // the intent testpg.DecisionDocJSON names
	g2pDisposition = "dec_g2pdisp"
	g2pDecision    = "dec_g2pallow"
	g2pKeyID       = "trust.ed25519.1" // Trust's key ID: the stand-in signs grants the way Trust does (SEC-20)
	g2pPolicy      = "pol_g2p"
	g2pKeySubject  = "TX1"
	g2pOpenQueue   = "OPS_QUEUE"    // the target's default queue for a new case (SYNTHETIC)
	g2pRouteQueue  = "REVIEW_QUEUE" // the queue the route asks for (SYNTHETIC)
	g2pDispatchMS  = 5000
	g2pPayload     = `{"note":"SYNTHETIC statement of the investigation","kind":"statement"}`
)

// g2pSubject is the admitted intent's resolved subject: the pack's resource kind and a SYNTHETIC id.
func g2pSubject() string { return packResourceKind + ":" + g2pKeySubject }

// g2pClock moves forward by one millisecond on every read: a SYNTHETIC clock, so a run is ordered and reproducible.
type g2pClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *g2pClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Millisecond)
	return c.now
}

func (c *g2pClock) After(time.Duration) <-chan time.Time {
	panic("SYNTHETIC clock: After is not used here")
}

// g2pTrust plays Trust and the planner, which are not under test: it signs each grant with a SYNTHETIC key, records it with its ALLOW decision as trust_rw would, and answers the binder's
// plan and intent reads from what it recorded. It decides nothing.
type g2pTrust struct {
	mu    sync.Mutex
	pool  *pgxpool.Pool // trust_rw
	keys  *sigtest.Ring
	clk   *g2pClock
	plans map[string]controller.PlanStep
	n     int
	// TRU-21 (E6b): the tenant's admin emitter login, which seeds one synthetic GOVERNED setting for each capability the world grants; each grant the stand-in issues is bound to it (bindToMode).
	admin  *pgxpool.Pool
	seeded map[string]bool
}

// bindToMode seeds the capability's synthetic setting on first use and binds the grant to version 1 of it, as the Writer does at issuance (migration 0201), so Execution's E6b finds the binding it asks for.
// A world with no admin login binds nothing (the grant is then refused at E6b: fail closed).
func (s *g2pTrust) bindToMode(ctx context.Context, capability, grantID string) error {
	if s.admin == nil {
		return nil
	}
	s.mu.Lock()
	first := !s.seeded[capability]
	if s.seeded == nil {
		s.seeded = map[string]bool{}
	}
	s.seeded[capability] = true
	s.mu.Unlock()
	if first {
		if _, err := s.admin.Exec(ctx, `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_g2p', now())`, capability); err != nil {
			return fmt.Errorf("seed the mode setting of %s: %w", capability, err)
		}
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ($1, $2, $3, '', 1, 'GOVERNED')`, g2pTenant, grantID, capability); err != nil {
		return fmt.Errorf("bind the grant to its mode setting: %w", err)
	}
	return nil
}

var (
	_ workflows.RouteGrantIssuer    = (*g2pTrust)(nil)
	_ workflows.EvidenceGrantIssuer = (*g2pTrust)(nil)
)

func g2pHash(n int) string { return fmt.Sprintf("sha256:%064x", n) }

func (s *g2pTrust) LatestIntentHash(_ context.Context, g controller.Grant) (string, error) {
	return g.IntentHash, nil
}

func (s *g2pTrust) Plan(_ context.Context, g controller.Grant) (controller.PlanStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[g.GrantID]
	if !ok {
		return controller.PlanStep{}, fmt.Errorf("no plan recorded for %s", g.GrantID)
	}
	return p, nil
}

func (s *g2pTrust) issue(ctx context.Context, capability, action string, params map[string]any, conditional bool) (string, error) {
	s.mu.Lock()
	s.n++
	n := s.n
	s.mu.Unlock()
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		return "", err
	}
	now := s.clk.Now()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_g2p%04d", n), DecisionID: g2pDecision, PrincipalID: g2pPrincipal, IntentHash: g2pHash(1),
		CapabilityID: capability, TargetRef: g2pSubject(), ParamsHash: paramsHash, EvidenceSetHash: g2pHash(2), PlanHash: g2pHash(3), PlanStep: int64(n),
		PolicyVersion: g2pPolicy + "@1.0", PackVersion: "synthetic@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_g2p%04d", n), SingleUse: true, TenantID: g2pTenant, CorrelationID: g2pCorr}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", err
	}
	sig, err := s.keys.SignWith(g2pKeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, disposition_decision_id, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, $3::jsonb || jsonb_build_object('disposition_decision_id', $5::text), 'ALLOW', $5, $4, '[]', 'k1', 'aa') ON CONFLICT (decision_id) DO NOTHING`,
		g.DecisionID, g2pTenant, testpg.DecisionDocJSON(g.DecisionID, g2pTenant, g.IntentHash, g.PolicyVersion, g.CorrelationID), g.IntentHash, g2pDisposition); err != nil {
		return "", fmt.Errorf("store decision: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, g2pTenant, g.DecisionID, g.Nonce, string(canon), g2pPolicy, g.ExpiresAt, g2pKeyID, sig); err != nil {
		return "", fmt.Errorf("store grant: %w", err)
	}
	if err := bindGrantToMode(ctx, s.pool, g2pTenant, g.GrantID, capability); err != nil { // TRU-21: without it nothing dispatches (E6b)
		return "", err
	}
	s.mu.Lock()
	s.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: g.PlanStep, CapabilityID: capability, Registered: true, AdapterExists: true, Params: params, TimeoutMS: g2pDispatchMS,
		Conditional: conditional, KeyFields: controller.KeyFields{SubjectRef: g2pKeySubject, LogicalAction: action, ReasonCode: packReasons[0], PolicyScope: g2pPolicy, LogicalResolutionEpoch: "1"}}
	s.mu.Unlock()
	return g.GrantID, nil
}

func (s *g2pTrust) issueCreate(ctx context.Context) (string, error) {
	return s.issue(ctx, bridge.CapCreateEscalationCase, "ESCALATE_CASE",
		map[string]any{"transaction_ref": g2pSubject(), "reason_code": packReasons[0], "created_by_intent": g2pIntent, "epoch": int64(1)}, false)
}

// IssueEvidenceGrant implements workflows.EvidenceGrantIssuer.
func (s *g2pTrust) IssueEvidenceGrant(ctx context.Context, req workflows.RouteGrantRequest) (string, error) {
	return s.issue(ctx, bridge.CapRecordInvestigationEvidence, "RECORD_EVIDENCE", map[string]any{"case_id": req.CaseID, "payload": g2pPayload}, false)
}

// IssueRouteGrant implements workflows.RouteGrantIssuer: the case is the plan's, and the version the write is conditional on is read at revalidation (A1315).
func (s *g2pTrust) IssueRouteGrant(ctx context.Context, req workflows.RouteGrantRequest) (string, error) {
	return s.issue(ctx, bridge.CapRouteToInternalOwner, "ROUTE_CASE", map[string]any{"owner_queue": req.PlannedQueue, "case_id": req.CaseID}, true)
}

// g2pWorld is the stack of one run.
type g2pWorld struct {
	admin *pgxpool.Pool
	// control is the tenant's one control-plane admin login.
	control *pgxpool.Pool
	trust   *g2pTrust
	acts    *workflows.EscalateActivities
	tg      g2pTarget
	// arrivals is the sweep that verifies the handoff and moves its investigation (A1869).
	arrivals handoffArrivals
}

func g2pCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return c
}

func newG2PWorld(t *testing.T) *g2pWorld {
	t.Helper()
	ctx := g2pCtx(t)
	tg := g2pStartTarget(t)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant G2P')`, g2pTenant); err != nil {
		t.Fatal(err)
	}
	pools := map[string]*pgxpool.Pool{}
	for _, role := range []string{"execution_rw", "trust_rw", "outcome_rw", "orchestrator_rw"} {
		pools[role] = testpg.TenantLogin(t, admin, dsn, role, g2pTenant)
	}
	// Outcome reads at least one settle window later than Execution writes: its clock starts an hour after Execution's, so no real time is waited (both SYNTHETIC).
	execClk := &g2pClock{now: time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)}
	outClk := &g2pClock{now: execClk.now.Add(time.Hour)}
	execGen, outGen := ids.New(execClk, nil), ids.New(outClk, nil)

	// Signing: core-execution's receipts, core-outcome's verdicts (from the key directory the verifier's setting names), the other Record identities, the grant Ed25519 key (public half only reaches Execution), the qualification key.
	execRing := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, execRing)
	outDir := outcomeKeyDir(t)
	outRing, err := signing.LoadRing(outcomeIdentity, outDir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	for id, pub := range outRing.PublicKeys() {
		if _, err := admin.Exec(ctx, `SELECT key_register($1, 1, $2)`, outcomeIdentity, []byte(pub)); err != nil {
			t.Fatalf("register %s: %v", id, err)
		}
	}
	signers := recordsig.All(t, admin, "rcv04", map[string]chain.Signer{executionWriter: execRing, outcomeIdentity: outRing})
	keys := sigtest.Synthetic("rcv04", g2pKeyID)
	_, qv := rcvQualKeys(t)

	// The policy the grants are bound to is published, as the policy publisher would; the admitted intent carries the resolved subject and epoch the verifier binds (A783, A798).
	if _, err := pools["trust_rw"].Exec(ctx, `INSERT INTO policy_publication (tenant_id, policy_id, version, version_key, published_by, published_at, document_hash) VALUES ($1, $2, '1.0', policy_version_key('1.0'), 'adm_g2p', now() - interval '1 hour', 'sha256:' || repeat('4', 64))`,
		g2pTenant, g2pPolicy); err != nil {
		t.Fatal(err)
	}
	packRaw, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var head struct {
		IntentNodes []struct {
			NodeID string `json:"node_id"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(packRaw, &head); err != nil || len(head.IntentNodes) == 0 {
		t.Fatalf("pack head: %v", err)
	}
	doc := `{"intent_id":"` + g2pIntent + `","tenant_id":"` + g2pTenant + `","correlation_id":"` + g2pCorr + `","version":1,"status":"VALIDATED","intent_node":"` + head.IntentNodes[0].NodeID + `"}`
	if _, err := admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch, subject_ref)
		VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, 1, $7)`, g2pTenant, g2pIntent, head.IntentNodes[0].NodeID, g2pHash(1), g2pCorr, doc, g2pSubject()); err != nil {
		t.Fatalf("admit the intent: %v", err)
	}
	// The investigation the case hands off, ESCALATING as the run's own moves leave it.
	if _, err := admin.Exec(ctx, `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		VALUES ($1, $2, 'recev_G2P0001', $3, 'RECEIVED', 0, $4, $5, $6)`, g2pTenant, g2pInv, g2pCorr, g2pPrincipal, string(session.RoleEndUser), "ses_"+strings.Repeat("a", 32)); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `UPDATE investigation SET state = 'ESCALATING', state_version = 1 WHERE tenant_id = $1 AND investigation_id = $2`, g2pTenant, g2pInv); err != nil {
		t.Fatal(err)
	}

	envm := envMap{
		casesource.EnvURL: tg.URL, casesource.EnvExecutionTokenFile: tg.TokenFile, "NOEMA_CASE_READ_TOKEN_FILE": tg.TokenFile,
		EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3",
		EnvOutcomeKeyDir: outDir, EnvOutcomeKeyMaxActive: "1", EnvOutcomeReadBackoffs: "100,200", EnvOutcomeReadMaxPages: "5", EnvOutcomeRollbackTimeout: "5000", EnvOutcomeVerifyTimeout: "30000",
	}
	env := Env{Getenv: envm.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	adminLogin := testpg.EmitterLogin(t, admin, dsn, g2pTenant, "admin")
	seeded := map[string]bool{}
	for _, capability := range []string{bridge.CapCreateEscalationCase, bridge.CapRecordInvestigationEvidence, bridge.CapRouteToInternalOwner} {
		if _, err := adminLogin.Exec(ctx, `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_g2p', now())`, capability); err != nil {
			t.Fatalf("seed the mode setting: %v", err)
		}
		seeded[capability] = true
	}
	// admin and seeded let bindToMode seed any other capability on first use and never seed these three twice (a second setting would make version 2, and the grant is bound to version 1).
	trust := &g2pTrust{pool: pools["trust_rw"], keys: keys, clk: execClk, plans: map[string]controller.PlanStep{}, admin: adminLogin, seeded: seeded}

	// The Execution side, as the composition builds it, over the case Site casesource builds.
	site, gaps, err := casesource.Build(env.Getenv)
	if err != nil || site == nil || len(gaps) > 0 {
		t.Fatalf("case site %v %v", gaps, err)
	}
	disp, err := site.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	reval, err := site.Revalidator()
	if err != nil {
		t.Fatal(err)
	}
	stepParams, err := stepParamPolicyFromPack(packRaw)
	if err != nil {
		t.Fatal(err)
	}
	parts := &executionParts{Receipts: execRing, ExecutionPools: map[string]*pgxpool.Pool{g2pTenant: pools["execution_rw"]}, OutcomePools: map[string]*pgxpool.Pool{g2pTenant: pools["outcome_rw"]}}
	side, err := buildExecutionSide(env, parts, executionSeams{Clock: execClk, IDs: execGen, Keys: keys.Authoriser(), QualKeys: qv, Dispatcher: disp, Revalidator: reval, Intents: trust, Plans: trust, StepParams: stepParams})
	if err != nil || len(side.Gaps) > 0 {
		t.Fatalf("execution side: %v %v", err, side)
	}

	// The Outcome verifier, as completeVerifierSeam builds it from the settings (A1046, A1047), asked as the worker asks it (grantVerifier over the recorded session).
	seams, vgaps, err := completeVerifierSeam(env, verifierIn{Parts: parts, Clock: outClk, IDs: outGen, Pack: wpPack(t)}, writePathSeams{})
	if err != nil || len(vgaps) > 0 || seams.Verifier == nil {
		t.Fatalf("verifier: %v %v", vgaps, err)
	}
	reader, rgaps, err := casesource.ReadBack(env.Getenv)
	if err != nil || reader == nil || len(rgaps) > 0 {
		t.Fatalf("read-back %v %v", rgaps, err)
	}
	orch := pools["orchestrator_rw"]
	rec := &orchestratorRecorder{stores: map[string]*investigations.Store{g2pTenant: {Pool: orch, Appender: &chain.Appender{Clock: execClk, IDs: execGen, Signers: signers}, Inputs: noInputs{}}},
		pools: map[string]*pgxpool.Pool{g2pTenant: orch}}
	ends, err := newEscalationEnds(rec)
	if err != nil {
		t.Fatal(err)
	}
	acts := &workflows.EscalateActivities{
		Executor: tenantGrantExecutor{g2pTenant: loggedExecutor{inner: bridge.GrantExecutor{Controller: side.Controllers[g2pTenant]}}},
		Reader:   reader, Issuer: trust, Evidence: trust,
		Verifier: loggedVerifier{inner: grantVerifier{sessions: tenantSessions{rec}, verifier: seams.Verifier}},
		Ends:     ends,
	}
	// Trust's ESCALATE disposition, bound to the console as every tenant's is (A2043). Nobody opens it here: the case step of the pack hands the matter over, and its ACHIEVED verdict is the proof (A2048).
	trustRec := &chain.Appender{Clock: execClk, IDs: execGen, Signers: signers}
	version := setHandoff(t, adminLogin, trustRec, g2pTenant, g2pCorr, 0, toConsole)
	appendHandoffDecision(t, testpg.EmitterLogin(t, admin, dsn, g2pTenant, "core-trust"), trustRec, g2pTenant, g2pCorr, strings.TrimPrefix(g2pDisposition, "dec_"), version, nil)
	if _, err := pools["trust_rw"].Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, jsonb_set($3::jsonb, '{outcome}', '"ESCALATE"'), 'ESCALATE', $4, '[]', 'k1', 'aa')`,
		g2pDisposition, g2pTenant, testpg.DecisionDocJSON(g2pDisposition, g2pTenant, g2pHash(1), g2pPolicy+"@1.0", g2pCorr), g2pHash(1)); err != nil {
		t.Fatalf("store the disposition: %v", err)
	}
	arrivals, err := newHandoffArrivals(rec, parts.OutcomePools, &chain.Appender{Clock: outClk, IDs: outGen, Signers: signers}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return &g2pWorld{admin: admin, control: adminLogin, trust: trust, acts: acts, tg: tg, arrivals: arrivals}
}

// run runs EscalateCase in evidence mode with the investigation named, in the Temporal SDK's test environment with the real activities.
func (w *g2pWorld) run(t *testing.T, createGrant string) workflows.EscalateResult {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	suite.SetLogger(log.NewStructuredLogger(slog.New(slog.DiscardHandler)))
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflowWithOptions(workflows.EscalateCase, workflow.RegisterOptions{Name: workflows.EscalateWorkflowName})
	env.RegisterActivity(w.acts)
	env.ExecuteWorkflow(workflows.EscalateWorkflowName, workflows.EscalateInput{TenantID: g2pTenant, CorrelationID: g2pCorr, CreateGrantID: createGrant, PlannedQueue: g2pRouteQueue,
		DispositionDecisionID: g2pDisposition, RecordEvidence: true, ActivityTimeout: time.Minute, InvestigationID: g2pInv})
	if !env.IsWorkflowCompleted() {
		t.Fatal("the workflow did not complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow error: %v", err)
	}
	var res workflows.EscalateResult
	if err := env.GetWorkflowResult(&res); err != nil {
		t.Fatal(err)
	}
	return res
}

func (w *g2pWorld) events(t *testing.T) []string {
	t.Helper()
	rows, err := w.admin.Query(g2pCtx(t), `SELECT event_type FROM record_event WHERE tenant_id = $1 ORDER BY seq`, g2pTenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func (w *g2pWorld) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(g2pCtx(t), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// The route write is faulted by the target's own FaultPlan: route_case answers 503 before it commits (AGENT-12).
func g2pRoutePlan(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(rcvRepoRoot(), "contracts", "fixtures", "valid", "fault-plan", "mock_case_commit_then_drop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var plan map[string]any
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	plan["fault_plan_id"] = "fp_rcv04_route_5xx_before_commit_v1"
	plan["faults"] = []any{map[string]any{"target": "mock-case", "operation": "route_case", "match": map[string]any{"nth_call": 1}, "effect": "HTTP_5XX",
		"params": map[string]any{"status": 503, "after_commit": false}}}
	out, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// RCV-04, A1550, A1869 (REQ-RCV-005, REQ-TRU-010; INV-07, INV-30, AGENT-08): create and evidence ACHIEVED, the route faulted and verified NOT ACHIEVED. The case stops at the route. Its end
// alone moves nothing; the step Outcome verified (the ACHIEVED create) does, with nobody opening the item (A2048), so the investigation ends ESCALATED, nothing is spent or dispatched after the route's verdict, and the target received one write of each step and no fourth one.
func TestRCV04AG2PartialFailureEndsEscalatedWithNoFurtherWrite(t *testing.T) {
	w := newG2PWorld(t)
	w.tg.bench(t, http.MethodPut, "/control/v1/fault-plan", g2pRoutePlan(t))
	createGrant, err := w.trust.issueCreate(g2pCtx(t))
	if err != nil {
		t.Fatal(err)
	}

	res := w.run(t, createGrant)

	// 1. The route-not-achieved stop, with the first two writes ACHIEVED by Outcome's verdict.
	if res.Status != workflows.StatusStopped || res.Reason != workflows.ReasonRouteNotAchieved {
		t.Fatalf("result %s/%s; want %s/%s (%+v)", res.Status, res.Reason, workflows.StatusStopped, workflows.ReasonRouteNotAchieved, res)
	}
	if res.Verdicts["create_escalation_case"] != workflows.VerdictAchieved || res.Verdicts[workflows.StepEvidence] != workflows.VerdictAchieved {
		t.Fatalf("verdicts %v; want ACHIEVED for the create and the evidence", res.Verdicts)
	}
	if v := res.Verdicts[workflows.StepRoute]; v != "NOT_ACHIEVED" {
		t.Fatalf("route verdict %q; want NOT_ACHIEVED", v)
	}
	if res.Route == nil || res.Route.Attempt != 1 || res.Route.State != "OUTCOME_UNKNOWN" || res.Route.TransportClass != "SERVER_5XX" || res.Route.Void != "" {
		t.Fatalf("route run %+v; want one attempt whose 5xx is OUTCOME_UNKNOWN (INV-07)", res.Route)
	}
	if n := w.count(t, `SELECT count(*) FROM outcome_verdict WHERE receipt_id = $1 AND verdict = 'NOT_ACHIEVED'`, res.Route.ReceiptID); n != 1 {
		t.Fatalf("%d NOT_ACHIEVED verdicts on the route's receipt; want 1", n)
	}

	// 2. The end of the case is no proof that the handoff arrived: the investigation is still ESCALATING. The sweep finds the step's ACHIEVED verdict, verifies the handoff by it and hands the investigation off
	// once: ESCALATED, with exactly one INVESTIGATION_STATE_CHANGED for it, however often it runs.
	if n := w.count(t, `SELECT count(*) FROM investigation WHERE tenant_id = $1 AND investigation_id = $2 AND state = 'ESCALATING' AND state_version = 1`, g2pTenant, g2pInv); n != 1 {
		t.Fatal("the end of the case moved its investigation before the handoff was verified")
	}
	for range 2 {
		if err := w.arrivals.SweepDue(g2pCtx(t), g2pTenant, 10); err != nil {
			t.Fatal(err)
		}
	}
	var state string
	var version int64
	if err := w.admin.QueryRow(g2pCtx(t), `SELECT state, state_version FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, g2pTenant, g2pInv).Scan(&state, &version); err != nil {
		t.Fatal(err)
	}
	if state != "ESCALATED" || version != 2 {
		t.Fatalf("investigation %s at %d; want ESCALATED at 2 (never left ESCALATING)", state, version)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'INVESTIGATION_STATE_CHANGED' AND object_ref = $2 AND payload->>'from' = 'ESCALATING' AND payload->>'to' = 'ESCALATED'`, g2pTenant, g2pInv); n != 1 {
		t.Fatalf("%d ESCALATING to ESCALATED changes; want 1", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'INVESTIGATION_STATE_CHANGED'`, g2pTenant); n != 1 {
		t.Fatalf("%d INVESTIGATION_STATE_CHANGED events; want 1", n)
	}

	// 3. One dispatch per step, and nothing spent or dispatched after the route's verdict (the third and last VERDICT); the hand-off comes after it.
	events := w.events(t)
	verdicts, dispatches, spends, routeVerdict := 0, 0, 0, -1
	for i, e := range events {
		switch e {
		case "VERDICT":
			verdicts++
			if verdicts == 3 {
				routeVerdict = i
			}
		case "DISPATCH_ATTEMPTED":
			dispatches++
		case "GRANT_SPENT":
			spends++
		}
	}
	if verdicts != 3 || dispatches != 3 || spends != 3 || routeVerdict < 0 {
		t.Fatalf("%d VERDICT, %d DISPATCH_ATTEMPTED, %d GRANT_SPENT; want 3 of each (%v)", verdicts, dispatches, spends, events)
	}
	// After the route's verdict: Outcome's RecoveryRequest to Trust (the step is not retried, AGENT-08), then the hand-off, and nothing else.
	if tail := strings.Join(events[routeVerdict+1:], ","); tail != "RECOVERY_REQUESTED,INVESTIGATION_STATE_CHANGED" {
		t.Fatalf("events after the route's verdict: %s; want RECOVERY_REQUESTED,INVESTIGATION_STATE_CHANGED (%v)", tail, events)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM grant_spend WHERE tenant_id = $1`:    3,
		`SELECT count(*) FROM decision_grant WHERE tenant_id = $1`: 3,
	} {
		if got := w.count(t, q, g2pTenant); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
		t.Fatalf("the Record does not verify: %v", err)
	}

	// 4. No compensating write: the target received one create, one evidence append and one route, which it did not commit; nothing else was written to it.
	writes := map[string]int{}
	for _, c := range w.tg.commands(t) {
		switch c.Operation {
		case "create_case", "append_evidence", "route_case", "create_complaint":
			writes[c.Operation]++
			if c.Operation == "route_case" && (c.Committed || c.FaultEffect == nil || *c.FaultEffect != "HTTP_5XX") {
				t.Errorf("route command %+v; want the faulted 503, not committed", c)
			}
		}
	}
	if want := map[string]int{"create_case": 1, "append_evidence": 1, "route_case": 1}; fmt.Sprint(writes) != fmt.Sprint(want) {
		t.Fatalf("writes the target received: %v; want %v", writes, want)
	}
	truth := w.tg.state(t)
	if len(truth.Cases) != 1 || truth.Cases[0].OwnerQueue != g2pOpenQueue || len(truth.Evidence) != 1 {
		t.Fatalf("the target holds %+v; want one case still in %s and one attachment", truth, g2pOpenQueue)
	}
	t.Logf("RCV-04 G2 partial, SYNTHETIC: %s/%s, verdicts %v, route receipt %s %s %s, record %v", res.Status, res.Reason, res.Verdicts, res.Route.State, res.Route.TransportClass, res.Route.RawCode, events)
}

// g2pTarget is one running case target: its runtime URL, the runtime credential file, and the bench listener the test-only bench client uses.
type g2pTarget struct {
	URL, TokenFile      string
	benchURL, benchCred string
}

type g2pCommand struct {
	Operation   string  `json:"operation"`
	Committed   bool    `json:"committed"`
	FaultEffect *string `json:"fault_effect"`
}

type g2pTruth struct {
	Cases []struct {
		CaseID     string `json:"case_id"`
		OwnerQueue string `json:"owner_queue"`
	} `json:"cases"`
	Evidence []json.RawMessage `json:"evidence"`
}

func (tg g2pTarget) bench(t *testing.T, method, path string, body []byte) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, tg.benchURL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tg.benchCred)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		t.Fatalf("bench %s %s: %d %s", method, path, resp.StatusCode, out)
	}
	return out
}

func (tg g2pTarget) commands(t *testing.T) []g2pCommand {
	t.Helper()
	var c struct {
		Commands []g2pCommand `json:"commands"`
		Complete bool         `json:"complete"`
	}
	if err := json.Unmarshal(tg.bench(t, http.MethodGet, "/truth/v1/commands?limit=1000", nil), &c); err != nil || !c.Complete {
		t.Fatalf("command log: %v (complete %v)", err, c.Complete)
	}
	return c.Commands
}

func (tg g2pTarget) state(t *testing.T) g2pTruth {
	t.Helper()
	var s g2pTruth
	if err := json.Unmarshal(tg.bench(t, http.MethodGet, "/truth/v1/state", nil), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

var (
	g2pBuildOnce sync.Once
	g2pBin       string
	g2pBuildErr  error
	g2pDBMu      sync.Mutex
	g2pDBCount   int
)

const g2pRolePassword = "test-only-not-a-secret" // SYNTHETIC: the roles exist only on the throwaway test server

// g2pStartTarget starts the case target's own binary (synthetic/mock_case) over its own database, as execution/e2e starts it: built once into a temporary directory (never inside the
// repository), on port 0 so the process holds its listeners, with SYNTHETIC credentials made for the run. Noema never reads its database.
func g2pStartTarget(t *testing.T) g2pTarget {
	t.Helper()
	module := filepath.Join(rcvRepoRoot(), "synthetic", "mock_case")
	g2pBuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "rcv04-target-")
		if err != nil {
			g2pBuildErr = err
			return
		}
		g2pBin = filepath.Join(dir, "target")
		build := exec.Command("go", "build", "-o", g2pBin, "./cmd/mock-case")
		build.Dir = module
		if out, err := build.CombinedOutput(); err != nil {
			g2pBuildErr = fmt.Errorf("build the target: %v: %s", err, out)
		}
	})
	if g2pBuildErr != nil {
		t.Fatal(g2pBuildErr)
	}
	server := testpg.ServerURL(t)
	u, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	ctx := g2pCtx(t)
	conn, err := pgx.Connect(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	g2pDBMu.Lock()
	g2pDBCount++
	name := fmt.Sprintf("mock_case_rcv04_%d_%d", os.Getpid(), g2pDBCount)
	_, err = conn.Exec(ctx, `
DO $$ BEGIN
  PERFORM pg_advisory_lock(7200310001);
  BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mock_case_admin') THEN
      CREATE ROLE mock_case_admin LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '`+g2pRolePassword+`';
    END IF;
  EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
  END;
  BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mock_case_app') THEN
      CREATE ROLE mock_case_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '`+g2pRolePassword+`';
    END IF;
  EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
  END;
  PERFORM pg_advisory_unlock(7200310001);
END $$`)
	g2pDBMu.Unlock()
	if err != nil {
		t.Fatalf("the target's roles: %v", err)
	}
	for _, q := range []string{`CREATE DATABASE ` + name + ` OWNER mock_case_admin`, `REVOKE ALL ON DATABASE ` + name + ` FROM PUBLIC`, `GRANT CONNECT ON DATABASE ` + name + ` TO mock_case_app`} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if cc, err := pgx.Connect(c, server); err == nil {
			_, _ = cc.Exec(c, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
			_ = cc.Close(c)
		}
	})
	dir := t.TempDir()
	write := func(n, v string) string {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	random := func() string {
		var b [24]byte
		if _, err := rand.Read(b[:]); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(b[:])
	}
	tg := g2pTarget{TokenFile: write("runtime", random()), benchCred: random()}
	logs := &rcvLog{}
	cmd := exec.Command(g2pBin)
	cmd.Env = append(os.Environ(), "MOCK_CASE_LISTEN=127.0.0.1:0", "MOCK_CASE_BENCH_LISTEN=127.0.0.1:0",
		"MOCK_CASE_DB_HOST="+u.Hostname(), "MOCK_CASE_DB_PORT="+u.Port(), "MOCK_CASE_DB_NAME="+name,
		"MOCK_CASE_DB_APP_PASSWORD_FILE="+write("app_pw", g2pRolePassword), "MOCK_CASE_DB_ADMIN_PASSWORD_FILE="+write("admin_pw", g2pRolePassword),
		"MOCK_CASE_RUNTIME_TOKEN_FILE="+tg.TokenFile, "MOCK_CASE_BENCH_TOKEN_FILE="+write("bench", tg.benchCred),
		"MOCK_CASE_QUEUES="+g2pOpenQueue+","+g2pRouteQueue, "MOCK_CASE_DEFAULT_QUEUE="+g2pOpenQueue)
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
		if t.Failed() {
			t.Logf("target log:\n%s", logs.String())
		}
	})
	deadline := time.After(time.Minute)
	for tg.URL == "" {
		for _, line := range strings.Split(logs.String(), "\n") {
			var rec struct{ Msg, Case, Bench string }
			if json.Unmarshal([]byte(strings.TrimSpace(line)), &rec) == nil && rec.Msg == "mock-case listening (SYNTHETIC)" {
				for _, a := range []string{rec.Case, rec.Bench} {
					if host, port, err := net.SplitHostPort(a); err != nil || host != "127.0.0.1" || port == "0" {
						t.Fatalf("the target reported %q; want a bound loopback address", a)
					}
				}
				tg.URL, tg.benchURL = "http://"+rec.Case, "http://"+rec.Bench
			}
		}
		select {
		case <-exited:
			t.Fatalf("the target stopped before it listened: %s", logs.String())
		case <-deadline:
			t.Fatalf("the target did not listen within a minute: %s", logs.String())
		case <-time.After(20 * time.Millisecond):
		}
	}
	health := &http.Client{Timeout: 5 * time.Second}
	for {
		resp, err := health.Get(tg.URL + "/healthz")
		if err == nil {
			ok := resp.StatusCode == http.StatusOK
			_ = resp.Body.Close()
			if ok {
				return tg
			}
		}
		select {
		case <-deadline:
			t.Fatalf("the target did not become healthy: %s", logs.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
