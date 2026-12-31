package outcomee2e_test

// The stack of the end-to-end tests: Execution and Outcome wired as production is wired, around the real synthetic ledger and a real PostgreSQL. The one write is the pack's governed reversal of a failed
// debit (A2309, A2310: the POC writes to the ledger target and to no case system): its descriptor, its binding file, its connector, its qualification record and its mode setting are the shipped ones or
// are provisioned through the same functions an operator uses. Trust is a stand-in that issues real signed grants. SYNTHETIC.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/outcome/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	tenant      = "ten_aa"
	principal   = "usr_100"
	correlation = "corr_us06a"
	txRecord    = "TX1"                         // the ledger's own id of the debit
	txRef       = "fin.transaction:" + txRecord // the reference Noema acts on
	amountMinor = 125000
	reasonCode  = "SYNTHETIC_E2E"
	intentRef   = "int_demo01"
	execKeyID   = "trust.ed25519.1" // Trust's key ID: the stand-in signs grants the way Trust does (SEC-20)
	// receiptKeyID is core-execution's Ed25519 key (DEC-2026-11-01-receipt-and-record-signing D4). The signer behind it is a
	// SYNTHETIC stand-in for EXE-07; the key is generated for each run and is never mounted anywhere else.
	receiptKeyID = "core-execution.ed25519.1"
	outcomeKeyID = "k_outcome_test"
	policyScope  = "pol_e2e"
	dispatchMS   = 1000 // shorter than the fault's 3500 ms hold, so the client gives up first
	capReverse   = "fin.cap.reverse_failed_debit"
	slotFamily   = "fin.slot.transaction_remedy"
	ledgerSource = "fin.src.core_ledger" // the pack's evidence source the target's version is read from
	logicalWrite = "REVERSE_FAILED_DEBIT"
	reversedOnce = "fin.outcome.debit.reversed_once"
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

func (c *tickClock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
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
	tg    *target
	conn  *effectsource.Connector
	step  controller.PlanStep // what the pack's descriptor gives every step of the capability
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

// write is what one issued grant asks for. The zero value of a member is the usual one.
type write struct {
	record  string // the ledger record; txRecord when empty
	version string // the policy version the decision was made under; 1.0 when empty
	reason  string // the reason code parameter; reasonCode when empty
	subject string // the grant's target; the record's own reference when empty
}

// issueWrite issues the grant for one reversal of the debit, bound to the version the ledger holds now.
func (s *trustStandIn) issueWrite(ctx context.Context) (string, error) {
	return s.issue(ctx, write{})
}

// issueWriteAt is issueWrite for a grant bound to policyScope@version.
func (s *trustStandIn) issueWriteAt(ctx context.Context, version string) (string, error) {
	return s.issue(ctx, write{version: version})
}

// issueWriteFor is issueWrite for another record, which it puts in the ledger first, so that several writes are independent of one another (each has its own idempotency key and its own slot).
func (s *trustStandIn) issueWriteFor(t testing.TB, ctx context.Context, record string) (string, error) {
	t.Helper()
	s.tg.load(t, record)
	return s.issue(ctx, write{record: record})
}

func (s *trustStandIn) issue(ctx context.Context, w write) (string, error) {
	if w.record == "" {
		w.record = txRecord
	}
	if w.version == "" {
		w.version = "1.0"
	}
	if w.reason == "" {
		w.reason = reasonCode
	}
	if w.subject == "" {
		w.subject = "fin.transaction:" + w.record
	}
	s.mu.Lock()
	s.n++
	n := s.n
	s.mu.Unlock()
	params, paramsHash, err := writeParams(w.record, w.reason)
	if err != nil {
		return "", err
	}
	token, err := s.conn.VersionToken(ctx, tenant, w.subject)
	if err != nil {
		return "", fmt.Errorf("read the version the grant is bound to: %w", err)
	}
	slot, err := slotkey.Derive(slotFamily, w.subject)
	if err != nil {
		return "", err
	}
	now := s.clk.Now()
	// A grant must carry the policy version of its decision record (migration 0012), so each policy version gets its own recorded decision.
	decisionID := "dec_us06"
	if w.version != "1.0" {
		decisionID += "v" + strings.ReplaceAll(w.version, ".", "")
	}
	g := controller.Grant{SchemaVersion: "2.0", GrantID: fmt.Sprintf("grt_us%04d", n), DecisionID: decisionID, PrincipalID: principal, IntentHash: hash(1),
		CapabilityID: capReverse, TargetRef: w.subject, ParamsHash: paramsHash, EvidenceSetHash: hash(2), PlanHash: hash(3), PlanStep: int64(n),
		TargetVersions: []controller.TargetVersion{{ResourceRef: w.subject, Source: ledgerSource, VersionToken: token}},
		PolicyVersion:  policyScope + "@" + w.version, PackVersion: "fintech@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_ab1%04d", n), SingleUse: true, TenantID: tenant, CorrelationID: correlation, SlotKey: slot, SlotEpoch: 1}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", err
	}
	sig, err := s.keys.SignWith(execKeyID, crypto.GrantV2SigningMessage(canon))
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
	if err := s.bindMode(ctx, g.GrantID); err != nil {
		return "", err
	}
	s.mu.Lock()
	s.plans[g.GrantID] = s.planStep(g.PlanHash, g.PlanStep, w.subject, params)
	s.mu.Unlock()
	return g.GrantID, nil
}

// writeParams are the parameters of the reversal, by the names the descriptor declares, and the hash a grant binds them by.
func writeParams(record, reason string) (map[string]any, string, error) {
	params := map[string]any{"original_ref": record, "amount_minor": int64(amountMinor), "reason_code": reason}
	h, err := crypto.HashOf(params)
	return params, h, err
}

// bindMode binds a grant to the capability's mode setting, as Trust's writer does (TRU-21, E6b).
func (s *trustStandIn) bindMode(ctx context.Context, grantID string) error {
	if _, err := s.pool.Exec(ctx, `INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ($1, $2, $3, '', 1, 'GOVERNED') ON CONFLICT DO NOTHING`, tenant, grantID, capReverse); err != nil {
		return fmt.Errorf("bind the grant to its mode setting: %w", err)
	}
	return nil
}

// planStep is the stored plan's step of a reversal: the pack's descriptor gives the connector, the command and the reads of the revalidation.
func (s *trustStandIn) planStep(planHash string, step int64, subject string, params map[string]any) controller.PlanStep {
	p := s.step
	p.PlanHash, p.Step, p.Params = planHash, step, params
	p.KeyFields = controller.KeyFields{SubjectRef: subject, LogicalAction: logicalWrite, ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"}
	return p
}

// keyOf is the idempotency key of PERD 27.2 for a write on a subject, computed here independently of the controller.
func keyOf(subject string) string {
	return crypto.IdempotencyKey(crypto.IdempotencyKeyFields{TenantID: tenant, PrincipalID: principal, SubjectRef: subject, LogicalAction: logicalWrite,
		ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"})
}

type outcomeSigner struct{ keys *crypto.KeyRing }

func (o outcomeSigner) Sign(ctx context.Context, b []byte) (verifier.Sig, error) {
	v, err := o.keys.SignWith(outcomeKeyID, b)
	return verifier.Sig{KeyID: outcomeKeyID, Value: v}, err
}

// publicKeys is Outcome's verify-only view of Execution's keys (a stand-in for the signing_key reader, W4).
type publicKeys map[string]receiptsig.PublicKey

func (p publicKeys) Lookup(_ context.Context, id string) (receiptsig.PublicKey, bool, error) {
	k, ok := p[id]
	return k, ok, nil
}

// stack is Execution and Outcome wired as production is wired, around the real synthetic ledger and a real PostgreSQL.
type stack struct {
	dsn      string
	pools    map[string]*pgxpool.Pool // the tenant's own logins by power role, as the stack made them
	admin    *pgxpool.Pool
	clk      *tickClock
	ctl      *controller.Controller
	trust    *trustStandIn
	tg       *target
	conn     *effectsource.Connector
	table    *binding.Table
	qualKeys string // the directory of the key the qualification records are verified with
	v        *verifier.Verifier
	def      predicate.Definition
	request  verifier.Request
	pubs     publicKeys // Outcome's view of Execution's public keys; a test replaces an entry to show a receipt is refused
}

func newStack(t *testing.T) *stack {
	t.Helper()
	return newStackOn(t, startLedger(t))
}

// newStackOn is the stack over a target already running.
func newStackOn(t *testing.T, tg *target) *stack {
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
	clk := &tickClock{now: wallNow().UTC().Truncate(time.Second).Add(-clockLag)} // SYNTHETIC
	gen := ids.New(clk, nil)
	execKeys := sigtest.Synthetic("outcome-e2e", execKeyID)
	ring := signingtest.Ring(t, 1) // core-execution's SYNTHETIC key, version 1: receiptKeyID
	signingtest.Register(t, admin, ring)
	outKeys := crypto.NewKeyRing(map[string][]byte{outcomeKeyID: []byte("synthetic-outcome-key-not-a-secret")})
	signers := recordsig.All(t, admin, "outcome-e2e", map[string]chain.Signer{"core-execution": ring})
	led := &ledger.Ledger{Pool: pool["execution_rw"], Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, RollbackTimeout: time.Minute, SerializationAttempts: 3}
	raw := packFile(t)
	table, step := boundCapability(t, raw)
	conn := newConnector(t, tg.URL, tg.ReadFile, tg.WriteFile)
	pool["operator"] = testpg.EmitterLogin(t, admin, dsn, tenant, "admin") // one login: the test database refuses a second role of the same name
	quals, qualKeys := provision(t, pool["operator"], pool["execution_rw"], step)
	modes, err := modegate.NewExecutionGate(pool["execution_rw"], clk)
	if err != nil {
		t.Fatal(err)
	}
	led.Modes, led.Quals = modes, quals
	trust := &trustStandIn{admin: admin, pool: pool["trust_rw"], keys: execKeys, clk: clk, led: led, tg: tg, conn: conn, step: step, plans: map[string]controller.PlanStep{}}
	ctl := &controller.Controller{Clock: clk, Keys: execKeys.Authoriser(), Receipts: ring, Grants: led, Bind: trust, Reval: bridge.ConnectorRevalidator{Connector: conn},
		Ledger: led, Out: bridge.ConnectorDispatcher{Table: table, Connector: conn}, IDs: gen, Quals: quals, Modes: modes}
	pack, err := predicate.LoadPack(raw)
	if err != nil {
		t.Fatal(err)
	}
	def := pack.Definitions[reversedOnce]
	st := &store.Store{Pool: pool["outcome_rw"], Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, RollbackTimeout: 5 * time.Second}
	pubs := publicKeys{receiptKeyID: {Key: ring.PublicKeys()[receiptKeyID], Status: receiptsig.Active}}
	v, err := verifier.New(verifier.Config{Clock: clk, Waiter: waiter{clk}, IDs: gen, Targets: map[string]verifier.TargetReader{"correction": effectread.Reader{Entity: "correction", Src: conn}}, Store: st, Signer: outcomeSigner{outKeys}, Authenticity: receiptsig.Checker{Keys: pubs}, Scope: pack.Scope,
		Budget: verifier.ReadBudget{Backoffs: []time.Duration{time.Second, 3 * time.Second, 9 * time.Second}, MaxPages: 3}})
	if err != nil {
		t.Fatal(err)
	}
	return &stack{dsn: dsn, pools: pool, admin: admin, clk: clk, ctl: ctl, trust: trust, tg: tg, conn: conn, table: table, qualKeys: qualKeys, v: v, def: def, pubs: pubs,
		request: verifier.Request{TenantID: tenant, TransactionRef: txRef, QueryableByKey: true,
			Bindings:   map[string]string{"subject_resource": txRef},
			Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}}}
}

// clockLag is how far behind real time the SYNTHETIC clock starts: the database's own now() stamps the effect slot, the mode setting and the qualification record, so the clock of the stack must never
// run ahead of it, whatever a test makes it jump.
const clockLag = 12 * time.Hour

func packFile(t testing.TB) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "packs", "fintech_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// boundCapability is the reversal as the shipped pack declares it: the binding table of its descriptor, and the part of a plan step that comes from the descriptor.
func boundCapability(t testing.TB, packRaw []byte) (*binding.Table, controller.PlanStep) {
	t.Helper()
	var pack struct {
		Capabilities []json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal(packRaw, &pack); err != nil {
		t.Fatal(err)
	}
	for _, raw := range pack.Capabilities {
		var d contracts.CapabilityDescriptorV3
		if err := json.Unmarshal(raw, &d); err != nil || string(d.CapabilityId) != capReverse {
			continue
		}
		b, err := binding.FromDescriptor(&d)
		if err != nil {
			t.Fatal(err)
		}
		table, err := binding.New([]binding.Descriptor{b})
		if err != nil {
			t.Fatal(err)
		}
		return table, controller.PlanStep{CapabilityID: capReverse, Registered: true, AdapterExists: true, TimeoutMS: dispatchMS, Conditional: true, GovernedWrite: true,
			ConnectorRef: b.ConnectorRef, ConnectorCommand: b.Operation, MinConnectorTier: string(d.GovernedWrite.MinConnectorTier), RevalidationReads: []string{"subject_resource.status"}}
	}
	t.Fatalf("the pack declares no %s", capReverse)
	return nil, controller.PlanStep{}
}

// newConnector is the core's connector over the shipped binding file, for the ledger at url with the credentials in the two files. The binding's other target is configured and never reached.
func newConnector(t testing.TB, url, readFile, writeFile string) *effectsource.Connector {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "vellum", "binding.json"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := effectsource.Build(tenant, raw, map[string]effectsource.Target{
		"ledger":   {BaseURL: url, ReadTokenFile: readFile, WriteTokenFile: writeFile, HTTP: &http.Client{}},
		"customer": {BaseURL: "http://127.0.0.1:9", ReadTokenFile: readFile, HTTP: &http.Client{}}})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// provision puts in the database what an operator provisions before a governed write may leave: a signed tier A qualification record of the connector command (REQ-EXE-010) and the capability's GOVERNED
// setting (REQ-TRU-017), each through its one function on the admin login.
func provision(t testing.TB, operator, exec *pgxpool.Pool, step controller.PlanStep) (*qualstore.Reader, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	qring := sigtest.NewRing(t, "outcome-e2e-qualification", "qualification.ed25519.1") // SYNTHETIC Ed25519 key of the identity `qualification` (A2010); the HMAC ring it replaces is gone
	// The crash matrix's child process loads the verifying key from this directory (qualsig.Load): the public key of the ring, as the keydir format names it (`qualification.ed25519.<N>.pub`, 64 hex).
	if err := os.WriteFile(filepath.Join(dir, "qualification.ed25519.1.pub"), []byte(hex.EncodeToString(qring.Public("qualification.ed25519.1"))+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := sign.New(qring, qring.Public("qualification.ed25519.1"))
	if err != nil {
		t.Fatal(err)
	}
	verify, err := qualsig.NewVerifier(qring.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	lag, now := int64(120), wallNow().UTC()
	sealed, err := signer.Seal(ctx, tenant, contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: step.ConnectorRef, Command: step.ConnectorCommand, Tier: contracts.ConnectorQualificationRecordV1TierA,
		QualifiedAt: contracts.CommonV1Timestamp(now.Add(-2 * clockLag).Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp(now.Add(2 * clockLag).Format(time.RFC3339)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Exec(ctx, `SELECT connector_qualification_provision($1)`, sealed); err != nil {
		t.Fatalf("provision the qualification: %v", err)
	}
	if _, err := operator.Exec(ctx, `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_e2e', now())`, capReverse); err != nil {
		t.Fatalf("set the mode: %v", err)
	}
	return &qualstore.Reader{Pool: exec, Verifier: verify}, dir
}

// ledger is the stack's own grant ledger, with its Record appender.
func (s *stack) ledger(t testing.TB) *ledger.Ledger {
	t.Helper()
	led, ok := s.ctl.Ledger.(*ledger.Ledger)
	if !ok {
		t.Fatalf("the stack's ledger is %T", s.ctl.Ledger)
	}
	return led
}

// reader is the tenant's record_read login, the only role that may read the Record. One login for each stack: the test database refuses a second role of the same name.
func (s *stack) reader(t testing.TB) *pgxpool.Pool {
	t.Helper()
	if s.pools["record_read"] == nil {
		s.pools["record_read"] = testpg.TenantLogin(t, s.admin, s.dsn, "record_read", tenant)
	}
	return s.pools["record_read"]
}

// connector is what the core needs of the ledger's connector to write: the write and the fresh read of the revalidation.
type connector interface {
	bridge.Applier
	bridge.StateReader
}

// withConnector is a copy of the controller whose revalidation and dispatch go through c.
func (s *stack) withConnector(c connector) controller.Controller {
	out := *s.ctl
	out.Out, out.Reval = bridge.ConnectorDispatcher{Table: s.table, Connector: c}, bridge.ConnectorRevalidator{Connector: c}
	return out
}

// After is not used by this test clock: a test that waits on it is wrong, so it says so.
func (c *tickClock) After(time.Duration) <-chan time.Time {
	panic("synthetic clock: After is not used here")
}
