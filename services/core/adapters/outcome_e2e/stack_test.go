package outcomee2e_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/outcome/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	tenant      = "ten_aa"
	principal   = "usr_100"
	correlation = "corr_us06a"
	txRef       = "TX1"
	reasonCode  = "CUSTOMER_DISPUTE_UNRECOGNIZED"
	intentRef   = "int_demo01"
	execKeyID   = "trust.ed25519.1" // Trust's key ID: the stand-in signs grants the way Trust does (SEC-20)
	// receiptKeyID is core-execution's Ed25519 key (DEC-2026-11-01-receipt-and-record-signing D4). The signer behind it is a
	// SYNTHETIC stand-in for EXE-07; the key is generated for each run and is never mounted anywhere else.
	receiptKeyID = "core-execution.ed25519.1"
	outcomeKeyID = "k_outcome_test"
	policyScope  = "pol_escalate"
	dispatchMS   = 1000 // shorter than the fault's 3500 ms hold, so the client gives up first
	caseOpened   = "fin.outcome.exception.case_opened"
)

// tickClock moves forward by one millisecond on every read and jumps on request: a synthetic clock (AGENT-25). One clock
// serves Execution and Outcome, as one clock source serves the core.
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

func (c *tickClock) jump(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// waiter is the simulated-time wait between read retries: it moves the clock and costs no real time.
type waiter struct{ clk *tickClock }

func (w waiter) Wait(_ context.Context, d time.Duration) error { w.clk.jump(d); return nil }

// trustStandIn plays the parts of Trust and the planner that are not built: it signs a grant with a synthetic key and
// stores it as the trust_rw role would, and answers the controller's Binder reads. A test fixture; it decides nothing.
type trustStandIn struct {
	mu    sync.Mutex
	pool  *pgxpool.Pool // trust_rw
	admin *pgxpool.Pool // stores the intent a grant is for
	keys  *sigtest.Ring
	clk   *tickClock
	led   *ledger.Ledger
	plans map[string]controller.PlanStep
	n     int
}

var _ controller.Binder = (*trustStandIn)(nil)

func (s *trustStandIn) LatestIntentHash(_ context.Context, g controller.Grant) (string, error) {
	return g.IntentHash, nil
}
func (s *trustStandIn) ActivePolicyVersion(_ context.Context, g controller.Grant) (string, error) {
	return g.PolicyVersion, nil
}

func (s *trustStandIn) DecisionStillAllowed(context.Context, controller.Grant) (bool, error) {
	return true, nil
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

// issueCreate issues the grant for create_escalation_case: no expected version, there is no case yet.
func (s *trustStandIn) issueCreate(ctx context.Context) (string, error) {
	return s.issueCreateAt(ctx, "1.0")
}

// issueCreateAt is issueCreate for a grant bound to policyScope@version.
func (s *trustStandIn) issueCreateAt(ctx context.Context, version string) (string, error) {
	s.mu.Lock()
	s.n++
	n := s.n
	s.mu.Unlock()
	params := map[string]any{"transaction_ref": txRef, "reason_code": reasonCode, "created_by_intent": intentRef, "epoch": int64(1)}
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		return "", err
	}
	now := s.clk.Now()
	// A grant must carry the policy version of its decision record (migration 0012), so each policy version gets its own recorded decision.
	decisionID := "dec_us06"
	if version != "1.0" {
		decisionID += "v" + strings.ReplaceAll(version, ".", "")
	}
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_us%04d", n), DecisionID: decisionID, PrincipalID: principal, IntentHash: hash(1),
		CapabilityID: capCreate, TargetRef: txRef, ParamsHash: paramsHash, EvidenceSetHash: hash(2), PlanHash: hash(3), PlanStep: int64(n),
		PolicyVersion: policyScope + "@" + version, PackVersion: "fintech@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_ab1%04d", n), SingleUse: true, TenantID: tenant, CorrelationID: correlation}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", err
	}
	sig, err := s.keys.SignWith(execKeyID, crypto.GrantSigningMessage(canon))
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
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, tenant, g.DecisionID, g.Nonce, string(canon), policyScope, g.ExpiresAt, execKeyID, sig); err != nil {
		return "", fmt.Errorf("store grant: %w", err)
	}
	s.mu.Lock()
	s.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: g.PlanStep, CapabilityID: g.CapabilityID, Registered: true, AdapterExists: true, Params: params,
		KeyFields: controller.KeyFields{SubjectRef: txRef, LogicalAction: "ESCALATE_CASE", ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"},
		TimeoutMS: dispatchMS}
	s.mu.Unlock()
	return g.GrantID, nil
}

// reader is Outcome's read-only view of the case system: the verifier's port over the core's case client. It exposes
// FindRecords and nothing else, so Outcome has no write method to call. It is the connector's adapter, so it is where a case
// becomes a generic target record and the owner queue becomes an attribute (A7).
type reader struct{ c adapters.Case }

func (r reader) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	page, err := r.c.FindCases(ctx, adapters.CaseQuery{TenantID: q.TenantID, IdempotencyKey: q.IdempotencyKey, PrincipalID: q.PrincipalID, TransactionRef: q.SubjectRef, Cursor: q.Cursor})
	if err != nil {
		var re *adapters.ReadError
		if !errors.As(err, &re) {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadUnavailable}
		}
		switch re.Failure {
		case adapters.ReadUnavailable:
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadUnavailable}
		case adapters.ReadMalformed:
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadMalformed}
		default:
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
		}
	}
	out := verifier.TargetPage{Complete: page.Complete, NextCursor: page.NextCursor}
	for _, c := range page.Items {
		rec := verifier.TargetRecord{ID: c.CaseID, TenantID: c.TenantID, PrincipalID: c.PrincipalID, IdempotencyKey: c.IdempotencyKey, SubjectRef: c.TransactionRef,
			Status: c.Status, CreatedByIntent: c.CreatedByIntent, Epoch: c.Epoch}
		if c.OwnerQueue != "" {
			rec.Attributes = map[string]string{"owner_queue": c.OwnerQueue}
		}
		out.Items = append(out.Items, rec)
	}
	return out, nil
}

type outcomeSigner struct{ keys *crypto.KeyRing }

func (o outcomeSigner) Sign(b []byte) (verifier.Sig, error) {
	v, err := o.keys.SignWith(outcomeKeyID, b)
	return verifier.Sig{KeyID: outcomeKeyID, Value: v}, err
}

// publicKeys is Outcome's verify-only view of Execution's keys (a stand-in for the signing_key reader, W4).
type publicKeys map[string]receiptsig.PublicKey

func (p publicKeys) Lookup(_ context.Context, id string) (receiptsig.PublicKey, bool, error) {
	k, ok := p[id]
	return k, ok, nil
}

// stack is Execution and Outcome wired as production is wired, around a real mock-case and a real PostgreSQL.
type stack struct {
	dsn     string
	pools   map[string]*pgxpool.Pool // the tenant's own logins by power role, as the stack made them
	admin   *pgxpool.Pool
	clk     *tickClock
	ctl     *controller.Controller
	trust   *trustStandIn
	cases   *synthetic_tushe.CaseClient
	v       *verifier.Verifier
	bench   bench
	def     predicate.Definition
	request verifier.Request
	pubs    publicKeys // Outcome's view of Execution's public keys; a test replaces an entry to show a receipt is refused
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
	pool := map[string]*pgxpool.Pool{}
	for _, role := range []string{"execution_rw", "trust_rw", "outcome_rw"} {
		pool[role] = testpg.TenantLogin(t, admin, dsn, role, tenant) // the tenant's own logins (DEBT-04)
	}
	clk := &tickClock{now: time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)} // SYNTHETIC
	gen := ids.New(clk, nil)
	execKeys := sigtest.Synthetic("outcome-e2e", execKeyID)
	ring := signingtest.Ring(t, 1) // core-execution's SYNTHETIC key, version 1: receiptKeyID
	signingtest.Register(t, admin, ring)
	outKeys := crypto.NewKeyRing(map[string][]byte{outcomeKeyID: []byte("synthetic-outcome-key-not-a-secret")})
	signers := recordsig.All(t, admin, "outcome-e2e", map[string]chain.Signer{"core-execution": ring})
	led := &ledger.Ledger{Pool: pool["execution_rw"], Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, RollbackTimeout: time.Minute, SerializationAttempts: 3}
	cases, err := synthetic_tushe.NewCaseClient(mc.URL, mc.TokenFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	trust := &trustStandIn{admin: admin, pool: pool["trust_rw"], keys: execKeys, clk: clk, led: led, plans: map[string]controller.PlanStep{}}
	out, reval := casePath(t, cases, cases, clk)
	ctl := &controller.Controller{Clock: clk, Keys: execKeys.Authoriser(), Receipts: ring, Grants: led, Bind: trust, Reval: reval,
		Ledger: led, Out: out, IDs: gen}

	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	pack, err := predicate.LoadPack(raw)
	if err != nil {
		t.Fatal(err)
	}
	def := pack.Definitions[caseOpened]
	st := &store.Store{Pool: pool["outcome_rw"], Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, RollbackTimeout: 5 * time.Second}
	pubs := publicKeys{receiptKeyID: {Key: ring.PublicKeys()[receiptKeyID], Status: receiptsig.Active}}
	v, err := verifier.New(verifier.Config{Clock: clk, Waiter: waiter{clk}, IDs: gen, Targets: map[string]verifier.TargetReader{"case": reader{cases}}, Store: st, Signer: outcomeSigner{outKeys}, Authenticity: receiptsig.Checker{Keys: pubs}, Scope: pack.Scope,
		Budget: verifier.ReadBudget{Backoffs: []time.Duration{time.Second, 3 * time.Second, 9 * time.Second}, MaxPages: 3}})
	if err != nil {
		t.Fatal(err)
	}
	return &stack{dsn: dsn, pools: pool, admin: admin, clk: clk, ctl: ctl, trust: trust, cases: cases, v: v, bench: newBench(t, mc), def: def, pubs: pubs,
		request: verifier.Request{TenantID: tenant, TransactionRef: txRef, QueryableByKey: true,
			Bindings:   map[string]string{"subject_resource": txRef, "intent_id": intentRef},
			Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}}}
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
func jsonMarshal(v any) ([]byte, error)   { return json.Marshal(v) }

// After is not used by this test clock: a test that waits on it is wrong, so it says so.
func (c *tickClock) After(time.Duration) <-chan time.Time {
	panic("synthetic clock: After is not used here")
}
