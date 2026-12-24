package main

// CAP-01 part 6, EC-E08 end to end (REQ-CAP-003; EC-E08; TM-18; INV-03, INV-07, INV-30, AGENT-08, AGENT-12; rulings A1548, A1580): the case system is down. Every create_case the
// target is sent is answered 503 before it commits, by the target's own FaultPlan (never a mock). Each such dispatch is OUTCOME_UNKNOWN. When the tenant's circuit of the capability has seen
// the pack's minimum of calls at the descriptor's error rate it opens, and the Record holds one CIRCUIT_STATE_CHANGED, appended as core-execution before the circuit refuses anything. The
// next grant is voided at E6 with CIRCUIT_OPEN and sent back to Trust as a RecoveryRequest: nothing is spent, nothing is dispatched, and no write is queued. The target saw exactly the
// faulted calls and holds no case.
// Real: a migrated PostgreSQL with the tenant's own logins; the synthetic case target's own binary over its own database; the Execution side exactly as buildExecutionSide composes it, with
// the circuits circuitLimitsOf reads from the real pack (its descriptors and its execution-limits file), over the case Site casesource builds. A stand-in plays Trust and the planner, as in
// execution/e2e: it signs and stores each grant with its ALLOW decision and answers the plan reads; Trust's decision is not under test. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

const (
	e08Tenant     = "ten_aa"
	e08Principal  = "usr_100"
	e08KeyID      = "trust.ed25519.1"
	e08Policy     = "pol_e08"
	e08Queue      = "OPS_QUEUE" // the target's only queue (SYNTHETIC)
	e08DispatchMS = 5000
)

func e08Corr(i int) string    { return fmt.Sprintf("corr_cap01e08%02d", i) }
func e08Intent(i int) string  { return fmt.Sprintf("int_cap01e08%02d", i) }
func e08Subject(i int) string { return fmt.Sprintf("TXE08%02d", i) }

// e08Clock moves forward by one millisecond on every read: a SYNTHETIC clock, so a run is ordered and reproducible, and the whole run stays inside one window of the circuit.
type e08Clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *e08Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Millisecond)
	return c.now
}

func (c *e08Clock) After(time.Duration) <-chan time.Time {
	panic("SYNTHETIC clock: After is not used here")
}

// e08Trust plays Trust and the planner, which are not under test: one case per grant, each with its own correlation, admitted intent and ALLOW decision.
type e08Trust struct {
	mu    sync.Mutex
	admin *pgxpool.Pool
	pool  *pgxpool.Pool // trust_rw
	keys  *sigtest.Ring
	clk   *e08Clock
	node  string
	plans map[string]controller.PlanStep
}

func (s *e08Trust) LatestIntentHash(_ context.Context, g controller.Grant) (string, error) {
	return g.IntentHash, nil
}

func (s *e08Trust) Plan(_ context.Context, g controller.Grant) (controller.PlanStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[g.GrantID]
	if !ok {
		return controller.PlanStep{}, fmt.Errorf("no plan recorded for %s", g.GrantID)
	}
	return p, nil
}

func e08Hash(n int) string { return fmt.Sprintf("sha256:%064x", n) }

// issue admits case i's intent and issues its one create grant, as Trust would.
func (s *e08Trust) issue(ctx context.Context, t *testing.T, i int) string {
	t.Helper()
	subject := packResourceKind + ":" + e08Subject(i)
	doc := `{"intent_id":"` + e08Intent(i) + `","tenant_id":"` + e08Tenant + `","correlation_id":"` + e08Corr(i) + `","version":1,"status":"VALIDATED","intent_node":"` + s.node + `"}`
	if _, err := s.admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch, subject_ref)
		VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, 1, $7)`, e08Tenant, e08Intent(i), s.node, e08Hash(1000+i), e08Corr(i), doc, subject); err != nil {
		t.Fatalf("admit intent %d: %v", i, err)
	}
	params := map[string]any{"transaction_ref": subject, "reason_code": packReasons[0], "created_by_intent": e08Intent(i), "epoch": int64(1)}
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		t.Fatal(err)
	}
	now := s.clk.Now()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_e08%04d", i), DecisionID: fmt.Sprintf("dec_e08%04d", i), PrincipalID: e08Principal, IntentHash: e08Hash(1000 + i),
		CapabilityID: bridge.CapCreateEscalationCase, TargetRef: subject, ParamsHash: paramsHash, EvidenceSetHash: e08Hash(2), PlanHash: e08Hash(3000 + i), PlanStep: 1,
		PolicyVersion: e08Policy + "@1.0", PackVersion: "synthetic@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_e08%04d", i), SingleUse: true, TenantID: e08Tenant, CorrelationID: e08Corr(i)}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := s.keys.SignWith(e08KeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', $4, '[]', 'k1', 'aa')`,
		g.DecisionID, e08Tenant, testpg.DecisionDocJSON(g.DecisionID, e08Tenant, g.IntentHash, g.PolicyVersion, g.CorrelationID), g.IntentHash); err != nil {
		t.Fatalf("store decision %d: %v", i, err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, e08Tenant, g.DecisionID, g.Nonce, string(canon), e08Policy, g.ExpiresAt, e08KeyID, sig); err != nil {
		t.Fatalf("store grant %d: %v", i, err)
	}
	if err := bindGrantToMode(ctx, s.pool, e08Tenant, g.GrantID, g.CapabilityID); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: g.PlanStep, CapabilityID: g.CapabilityID, Registered: true, AdapterExists: true, Params: params, TimeoutMS: e08DispatchMS,
		KeyFields: controller.KeyFields{SubjectRef: e08Subject(i), LogicalAction: "ESCALATE_CASE", ReasonCode: packReasons[0], PolicyScope: e08Policy, LogicalResolutionEpoch: "1"}}
	s.mu.Unlock()
	return g.GrantID
}

// e08World is the stack of one run.
type e08World struct {
	admin *pgxpool.Pool
	trust *e08Trust
	ctl   *controller.Controller
	tg    e08Target
	pol   breaker.Policy // the pack's own breaker policy, read through its own loader
}

func e08Ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	return c
}

func newE08World(t *testing.T) *e08World {
	t.Helper()
	ctx := e08Ctx(t)
	tg := e08StartTarget(t)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant EC-E08')`, e08Tenant); err != nil {
		t.Fatal(err)
	}
	pools := map[string]*pgxpool.Pool{}
	for _, role := range []string{"execution_rw", "trust_rw", "outcome_rw"} {
		pools[role] = testpg.TenantLogin(t, admin, dsn, role, e08Tenant)
	}
	clk := &e08Clock{now: time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)}
	execRing := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, execRing)
	keys := sigtest.Synthetic("cap01-e08", e08KeyID)
	e08Hash := "sha256:" + strings.Repeat("4", 64)
	if err := testpg.PublishPolicyAt(t, admin, e08Tenant, e08Policy, "1.0", &e08Hash, clock.System{}.Now().Add(-time.Hour)); err != nil {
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
	envm := envMap{casesource.EnvURL: tg.URL, casesource.EnvExecutionTokenFile: tg.TokenFile,
		EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3"}
	env := Env{Getenv: envm.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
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
	// The circuits, exactly as the write path reads them from the served pack.
	limit, err := circuitLimitsOf([]*trustpack.Pack{capPack(t)})
	if err != nil {
		t.Fatalf("circuit limits: %v", err)
	}
	governedModes(t, testpg.EmitterLogin(t, admin, dsn, e08Tenant, "admin"), bridge.CapCreateEscalationCase)
	trust := &e08Trust{admin: admin, pool: pools["trust_rw"], keys: keys, clk: clk, node: head.IntentNodes[0].NodeID, plans: map[string]controller.PlanStep{}}
	parts := &executionParts{Receipts: execRing, ExecutionPools: map[string]*pgxpool.Pool{e08Tenant: pools["execution_rw"]}, OutcomePools: map[string]*pgxpool.Pool{e08Tenant: pools["outcome_rw"]}}
	side, err := buildExecutionSide(env, parts, executionSeams{Clock: clk, IDs: ids.New(clk, nil), Keys: keys.Authoriser(), QualKeys: sideQuals{}, Dispatcher: disp, Revalidator: reval, Intents: trust,
		Plans: trust, StepParams: stepParams, Circuits: limit})
	if err != nil || len(side.Gaps) > 0 {
		t.Fatalf("execution side: %v %v", err, side)
	}
	return &e08World{admin: admin, trust: trust, ctl: side.Controllers[e08Tenant], tg: tg, pol: capPolicy(t, capPack(t))}
}

func (w *e08World) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(e08Ctx(t), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// e08DownPlan is the case system down: every create_case is answered 503 before it commits, by the target's own FaultPlan (AGENT-12).
func e08DownPlan(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(e08RepoRoot(), "contracts", "fixtures", "valid", "fault-plan", "mock_case_commit_then_drop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var plan map[string]any
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	plan["fault_plan_id"] = "fp_cap01_ec_e08_case_system_down_v1"
	plan["faults"] = []any{map[string]any{"target": "mock-case", "operation": "create_case", "effect": "HTTP_5XX", "params": map[string]any{"status": 503, "after_commit": false}}}
	out, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// EC-E08 (REQ-CAP-003; TM-18): with the case system down, the circuit opens on the pack's own numbers, the change is on the Record before anything is refused, and the next grant is
// voided at E6 with no spend, no dispatch and no queued write; the target saw only the dispatched grants' revalidation reads and faulted creates, and holds no case.
func TestCAP01ECE08TheCaseSystemIsDownSoTheCircuitOpensAndNothingIsDispatched(t *testing.T) {
	w := newE08World(t)
	w.tg.bench(t, http.MethodPut, "/control/v1/fault-plan", e08DownPlan(t))
	ctx := e08Ctx(t)
	n := w.pol.MinSamples

	// 1. Each of the pack's minimum of calls is dispatched once, answered 503 before commit, and is OUTCOME_UNKNOWN.
	for i := 1; i <= n; i++ {
		out, err := w.ctl.Execute(ctx, e08Tenant, w.trust.issue(ctx, t, i))
		if err != nil {
			t.Fatalf("grant %d: %v", i, err)
		}
		if out.Void != "" || out.Receipt == nil || out.Receipt.State != controller.StateOutcomeUnknown {
			t.Fatalf("grant %d: outcome %+v; want a receipt OUTCOME_UNKNOWN (a 5xx is never an outcome)", i, out)
		}
	}
	// 2. The circuit opened, and the Record holds exactly that one change, as core-execution, at the 4.8 minor, with the window's own counts.
	var writtenBy, minor, raw string
	var circuitSeq int64
	if err := w.admin.QueryRow(ctx, `SELECT written_by, schema_version, payload::text, seq FROM record_event WHERE tenant_id = $1 AND event_type = 'CIRCUIT_STATE_CHANGED'`, e08Tenant).
		Scan(&writtenBy, &minor, &raw, &circuitSeq); err != nil {
		t.Errorf("exactly one CIRCUIT_STATE_CHANGED: %v", err)
	} else {
		want, _ := contracts.EventMinor("CIRCUIT_STATE_CHANGED")
		var p contracts.RecordEventV4CircuitStateChangedPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatalf("the payload is not a CircuitStateChangedPayload: %v", err)
		}
		if writtenBy != executionWriter || minor != want || string(p.CapabilityId) != bridge.CapCreateEscalationCase || p.FromState != "CLOSED" || p.ToState != "OPEN" ||
			p.Reason != contracts.RecordEventV4CircuitChangeReasonERRORRATEREACHED || p.WindowCalls != int64(n) || p.WindowFailures != int64(n) {
			t.Errorf("event by %s at %s, payload %+v; want core-execution at %s, CLOSED to OPEN for the error rate over %d calls, all failed", writtenBy, minor, p, want, n)
		}
	}

	// 3. The next grant, of a new case: voided at E6, back to Trust as a RecoveryRequest, nothing spent or dispatched.
	next := w.trust.issue(ctx, t, n+1)
	out, err := w.ctl.Execute(ctx, e08Tenant, next)
	if err != nil {
		t.Fatal(err)
	}
	if out.Void != controller.VoidCircuitOpen || out.Receipt != nil {
		t.Errorf("outcome %+v; want the grant voided with CIRCUIT_OPEN and no receipt", out)
	}
	if got := w.count(t, `SELECT count(*) FROM recovery_request WHERE tenant_id = $1 AND grant_id = $2 AND reason = 'CIRCUIT_OPEN'`, e08Tenant, next); got != 1 {
		t.Errorf("%d RecoveryRequests for the refused grant; want 1, for Trust (its delivery is not asserted here)", got)
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_VOIDED' AND payload ->> 'reason' = 'CIRCUIT_OPEN'`, e08Tenant); got != 1 {
		t.Errorf("%d GRANT_VOIDED events that say CIRCUIT_OPEN; want 1", got)
	}
	for _, ev := range []string{"GRANT_SPENT", "DISPATCH_ATTEMPTED"} {
		if got := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2`, e08Tenant, ev); got != n {
			t.Errorf("%d %s; want %d, one per faulted call and none for the refused grant", got, ev, n)
		}
		if got := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2 AND correlation_id = $3`, e08Tenant, ev, e08Corr(n+1)); got != 0 {
			t.Errorf("the refused grant has %d %s; want 0", got, ev)
		}
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_VOIDED' AND correlation_id = $2 AND seq > $3`, e08Tenant, e08Corr(n+1), circuitSeq); got != 1 {
		t.Errorf("%d GRANT_VOIDED of the refused grant after the circuit's change; want 1 (the change is recorded before anything is refused)", got)
	}

	// 4. The target saw, for each dispatched grant, its revalidation read and the faulted create, none committed; the refused grant reached it not at all (voided at E6, before
	// revalidation). It holds no case: no blind write was queued.
	ops := map[string]int{}
	for _, c := range w.tg.commands(t) {
		ops[c.Operation]++
		if c.Committed {
			t.Errorf("command %+v committed; want none", c)
		}
		if c.Operation == "create_case" && (c.FaultEffect == nil || *c.FaultEffect != "HTTP_5XX") {
			t.Errorf("command %+v; want every create_case answered by the fault", c)
		}
	}
	if len(ops) != 2 || ops["create_case"] != n || ops["find_cases"] != n {
		t.Errorf("the target received %v; want %d create_case and %d find_cases (the revalidation reads), and nothing for the refused grant", ops, n, n)
	}
	if s := w.tg.state(t); len(s.Cases) != 0 {
		t.Errorf("the target holds %d cases; want none", len(s.Cases))
	}
}

// e08RepoRoot is the repository root from this package's directory.
func e08RepoRoot() string { return filepath.Join("..", "..", "..", "..") }

type e08Target struct {
	URL, TokenFile      string
	benchURL, benchCred string
}

type e08Command struct {
	Operation   string  `json:"operation"`
	Committed   bool    `json:"committed"`
	FaultEffect *string `json:"fault_effect"`
}

type e08Truth struct {
	Cases []json.RawMessage `json:"cases"`
}

func (tg e08Target) bench(t *testing.T, method, path string, body []byte) []byte {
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

func (tg e08Target) commands(t *testing.T) []e08Command {
	t.Helper()
	var c struct {
		Commands []e08Command `json:"commands"`
		Complete bool         `json:"complete"`
	}
	if err := json.Unmarshal(tg.bench(t, http.MethodGet, "/truth/v1/commands?limit=1000", nil), &c); err != nil || !c.Complete {
		t.Fatalf("command log: %v (complete %v)", err, c.Complete)
	}
	return c.Commands
}

func (tg e08Target) state(t *testing.T) e08Truth {
	t.Helper()
	var s e08Truth
	if err := json.Unmarshal(tg.bench(t, http.MethodGet, "/truth/v1/state", nil), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// e08Log collects the target's output.
type e08Log struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *e08Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *e08Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

var (
	e08BuildOnce sync.Once
	e08Bin       string
	e08BuildErr  error
	e08DBMu      sync.Mutex
	e08DBCount   int
)

const e08RolePassword = "test-only-not-a-secret" // SYNTHETIC: the roles exist only on the throwaway test server

// e08StartTarget starts the case target's own binary (synthetic/mock_case) over its own database, as execution/e2e starts it: built once into a temporary directory (never inside the
// repository), on port 0, with SYNTHETIC credentials made for the run. Noema never reads its database.
func e08StartTarget(t *testing.T) e08Target {
	t.Helper()
	module := filepath.Join(e08RepoRoot(), "synthetic", "mock_case")
	e08BuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cap01-target-")
		if err != nil {
			e08BuildErr = err
			return
		}
		e08Bin = filepath.Join(dir, "target")
		build := exec.Command("go", "build", "-o", e08Bin, "./cmd/mock-case")
		build.Dir = module
		if out, err := build.CombinedOutput(); err != nil {
			e08BuildErr = fmt.Errorf("build the target: %v: %s", err, out)
		}
	})
	if e08BuildErr != nil {
		t.Fatal(e08BuildErr)
	}
	server := testpg.ServerURL(t)
	u, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	ctx := e08Ctx(t)
	conn, err := pgx.Connect(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	e08DBMu.Lock()
	e08DBCount++
	name := fmt.Sprintf("mock_case_cap01_%d_%d", os.Getpid(), e08DBCount)
	_, err = conn.Exec(ctx, `
DO $$ BEGIN
  PERFORM pg_advisory_lock(7200310001);
  BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mock_case_admin') THEN
      CREATE ROLE mock_case_admin LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '`+e08RolePassword+`';
    END IF;
  EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
  END;
  BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mock_case_app') THEN
      CREATE ROLE mock_case_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '`+e08RolePassword+`';
    END IF;
  EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
  END;
  PERFORM pg_advisory_unlock(7200310001);
END $$`)
	e08DBMu.Unlock()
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
	tg := e08Target{TokenFile: write("runtime", random()), benchCred: random()}
	logs := &e08Log{}
	cmd := exec.Command(e08Bin)
	cmd.Env = append(os.Environ(), "MOCK_CASE_LISTEN=127.0.0.1:0", "MOCK_CASE_BENCH_LISTEN=127.0.0.1:0",
		"MOCK_CASE_DB_HOST="+u.Hostname(), "MOCK_CASE_DB_PORT="+u.Port(), "MOCK_CASE_DB_NAME="+name,
		"MOCK_CASE_DB_APP_PASSWORD_FILE="+write("app_pw", e08RolePassword), "MOCK_CASE_DB_ADMIN_PASSWORD_FILE="+write("admin_pw", e08RolePassword),
		"MOCK_CASE_RUNTIME_TOKEN_FILE="+tg.TokenFile, "MOCK_CASE_BENCH_TOKEN_FILE="+write("bench", tg.benchCred),
		"MOCK_CASE_QUEUES="+e08Queue, "MOCK_CASE_DEFAULT_QUEUE="+e08Queue)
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
