package main

// RCV-06, ruling A1438 (REQ-RCV-003, REQ-VER-003, REQ-TRU-014, REQ-EXE-009, REQ-STM-002; INV-03, INV-07, INV-17, INV-37, AGENT-07, AGENT-08, AGENT-12). The real-stack rig of the recovery gaps.
// Real: a migrated PostgreSQL; the synthetic target's own binary over its own database; the Execution side as the composition builds it (buildExecutionSide: the Controller, the store, the
// binder over the tenant's own execution login, the qualification reader); the governed route and connector (effectsource over the pack's binding file); the Outcome verifier and its request
// source as buildVerifier assembles them; the governed Outcome wrapper with its finding store, slot settler and qualification horizons; the governed gate with the slot view plugged by
// plugGovernedSlots and the exposure reader over the Trust login; the Record's dispatch count (trustpg) behind trustport.Dispatches; Trust's intake, T1 to T15, over doubles of the reads this rig
// does not exercise (rcv06_trust_test.go), whose Recorder issues a real signed decision-grant v2 as trust_rw would. The Interpreter, Evidence, Explainer
// and Admissions ports are doubles. All data is SYNTHETIC (AGENT-25); the faults are the target's own (AGENT-12).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/execution/slotsettle"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	journalport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/journal"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	rcvTenant   = "ten_rcvsix"
	rcvUser     = "usr_rcvsix"
	rcvCorr     = "corr_rcvsix"
	rcvIntent   = "int_synth01@1"
	rcvPolicy   = "pol_rcvsix"
	rcvGrantKey = "trust.ed25519.1" // Trust's key ID: the rig signs grants the way Trust does (SEC-20)
	rcvRecordID = "ENT-1001"        // a seeded subject of the synthetic target whose original write failed
	rcvAmount   = int64(125000)
)

var (
	rcvIntentHash = "sha256:" + strings.Repeat("1", 64)
)

var (
	rcvSession = orchestrator.Session{TenantID: rcvTenant, PrincipalID: rcvUser, Role: string(session.RoleEndUser)}
	rcvTurn    = orchestrator.Turn{InvestigationID: "inv_rcvsix", CorrelationID: rcvCorr, Text: "Put right the entry that failed", InputReceivedRef: "recev_rcvsix", RequestID: "7d1e0c2a-6b3f-4e8a-9c5d-0a1b2c3d4e5f"}
)

// rcvClock is real time minus a lag that only shrinks, and never runs ahead of real time: the database's now() and the effect slot's own timestamps stay in order with it, and the settle window's
// wait takes the lag up instead of real time. It starts more than the pack's settle window behind, so the one wait covers the window and ends at real time.
type rcvClock struct {
	mu  sync.Mutex
	off time.Duration
}

func (c *rcvClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clock.System{}.Now().UTC().Add(c.off)
}
func (c *rcvClock) jump(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d > 0 {
		c.off = 0 // a wait ends at real time: never short of what was asked (the lag exceeds every wait the rig asks for), never ahead of the database
	}
}
func (c *rcvClock) After(d time.Duration) <-chan time.Time {
	c.jump(d)
	ch := make(chan time.Time, 1)
	ch <- c.Now()
	return ch
}

type rcvWaiter struct{ c *rcvClock }

func (w rcvWaiter) Wait(_ context.Context, d time.Duration) error { w.c.jump(d); return nil }

// rcvWrite is the one governed write a rig makes: the pack file that declares it, which of that pack's governed capabilities it is, the target's record, the step's parameters and, for a write with a
// magnitude, its amount in minor units. The capability is chosen by a property of its descriptor, never by its ID (INV-14).
type rcvWrite struct {
	packFile string
	chosen   func(contracts.CapabilityDescriptorV3) bool
	record   string
	amount   int64 // zero: the write has no magnitude
	params   func(subject string) map[string]any
}

// rcvRemedy is the write RCV-06's tests make: the pack's first compensating write, on a seeded failed original.
func rcvRemedy() rcvWrite {
	return rcvWrite{packFile: "fintech_v1.json", record: rcvRecordID, amount: rcvAmount,
		chosen: func(d contracts.CapabilityDescriptorV3) bool { return d.GovernedWrite.Archetype == "COMPENSATING" },
		params: func(subject string) map[string]any {
			return map[string]any{"original_ref": rcvRecordOf(subject), "amount_minor": rcvAmount, "reason_code": "SYNTHETIC_RCV"}
		}}
}

// rcvRig is the real stack behind a WriteRunner.
type rcvRig struct {
	write                 rcvWrite
	remedy                bool // the write is compensating: the finality gate answers for it and its original write is watched
	minTier               string
	dsn                   string
	t                     *testing.T
	admin                 *pgxpool.Pool
	pools                 map[string]*pgxpool.Pool
	clk                   *rcvClock
	tg                    *rcvTarget
	overWire              bool
	kind, recordID        string
	amount                int64
	policyVersion         string                  // of rcvPolicy: what the stand-in decides under
	grantAs               func(*controller.Grant) // changes the next grants before they are signed: what a defect of Trust would issue
	wrapReval             func(rcvBuilt, controller.Revalidator) controller.Revalidator
	verifier              orchestrator.Verifier // Outcome's, as the runner asks it
	adm                   *pgxpool.Pool         // the tenant's control plane
	px                    *wire.Proxy           // the fault proxy, with rcvOverWire
	circuits              *circuitLimits
	conn                  *effectsource.Connector
	ctl                   *controller.Controller
	keys                  *sigtest.Ring
	gate                  *governedGate
	trust                 *intake.Service // Trust's real intake (rcv06_trust_test.go)
	dispatches            trustport.Dispatches
	run                   *orchestrator.WriteRunner
	journal               journalport.Port
	cap, family, subject  string
	connectorRef, command string
	packVersion           string
	intentNode            string

	mu         sync.Mutex
	plans      map[string]controller.PlanStep
	grants     []string
	changes    []orchestrator.Change
	decisions  []orchestrator.Decision
	counts     []intake.DispatchCount
	countKey   intake.DispatchKey // the key T12 last asked for
	forceAllow bool               // test 5: the stand-in issues an ALLOW whatever the gate says (a defect of Trust the runner must refuse)
	beforeOnce func()             // armed once, called before the next verification (the fault's timing)
	lastTok    string             // the version token the stand-in last read
	n          int
}

func rcvCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// rcvBindingFile is the binding file under adapters/ that binds the governed capability's command; the core names no target.
func rcvBindingFile(t *testing.T, command string) ([]byte, string, string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join("..", "..", "adapters", "*", "binding.json"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Kinds    map[string]string `json:"kinds"`
			Commands map[string]struct {
				Kind string `json:"kind"`
			} `json:"commands"`
		}
		if json.Unmarshal(raw, &doc) != nil {
			continue
		}
		if c, ok := doc.Commands[command]; ok && doc.Kinds[c.Kind] != "" {
			return raw, c.Kind, doc.Kinds[c.Kind]
		}
	}
	t.Fatalf("no binding file binds %q", command)
	return nil, "", ""
}

func newRCVRig(t *testing.T, opts ...func(*rcvRig)) *rcvRig {
	t.Helper()
	return newRCVRigFor(t, rcvRemedy(), opts...)
}

// rcvOverWire puts the conformance suite's fault proxy (a real connection, AGENT-12) between the connector and the target: r.px arms what the target itself cannot do.
func rcvOverWire(r *rcvRig) { r.overWire = true }

// rcvWithCircuits gates E6 with the circuits of the shipped pack, as the write path reads them.
func rcvWithCircuits(r *rcvRig) {
	limit, err := circuitLimitsOf([]*trustpack.Pack{capPack(r.t)})
	if err != nil {
		r.t.Fatalf("circuit limits: %v", err)
	}
	r.circuits = limit
}

// rcvWriting makes the rig write with the governed capability on the record, for the amount (0: the write has no amount).
func rcvWriting(capability, record string, amount int64) func(*rcvRig) {
	return func(r *rcvRig) {
		r.write = rcvWrite{packFile: "fintech_v1.json", record: record, amount: amount,
			chosen: func(d contracts.CapabilityDescriptorV3) bool { return string(d.CapabilityId) == capability },
			params: func(subject string) map[string]any {
				params := map[string]any{"original_ref": rcvRecordOf(subject), "reason_code": "SYNTHETIC_RCV"}
				if amount != 0 {
					params["amount_minor"] = amount
				}
				return params
			}}
	}
}

// newRCVRigFor is the rig for one governed write of a pack.
func newRCVRigFor(t *testing.T, w rcvWrite, opts ...func(*rcvRig)) *rcvRig {
	t.Helper()
	ctx := rcvCtx(t)
	admin, dsn := migratedDatabase(t)
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant RCV')`, rcvTenant); err != nil {
		t.Fatal(err)
	}
	// The tenant is SYNTHETIC in class as in name: the key custody is asked at grant issuance of a real tenant only (A2017, A1894), and these rigs prove the write path, not the custody.
	if _, err := admin.Exec(ctx, `SELECT tenant_class_set($1, 'SYNTHETIC')`, rcvTenant); err != nil {
		t.Fatal(err)
	}
	r := &rcvRig{write: w, t: t, admin: admin, pools: map[string]*pgxpool.Pool{}, clk: &rcvClock{off: -45 * time.Second}, plans: map[string]controller.PlanStep{}, policyVersion: "1.0", recordID: w.record, amount: w.amount}
	for _, o := range opts {
		o(r)
	}
	w, r.recordID, r.amount = r.write, r.write.record, r.write.amount // an option may choose another write
	for _, role := range []string{"execution_rw", "trust_rw", "outcome_rw", "record_read"} {
		r.pools[role] = testpg.TenantLogin(t, admin, dsn, role, rcvTenant)
	}
	r.dsn = dsn
	gen := ids.New(r.clk, nil)

	// The pack: the governed capability, its binding and its outcome (the pack is data; the core names none of it).
	packRaw, err := os.ReadFile(filepath.Join(psrcPacks(), w.packFile))
	if err != nil {
		t.Fatal(err)
	}
	var packHead struct {
		PackID      string `json:"pack_id"`
		Version     string `json:"pack_version"`
		IntentNodes []struct {
			NodeID string `json:"node_id"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(packRaw, &packHead); err != nil || len(packHead.IntentNodes) == 0 {
		t.Fatalf("pack head: %v", err)
	}
	r.packVersion = packHead.PackID + "@" + packHead.Version
	r.intentNode = packHead.IntentNodes[0].NodeID
	ds := packDescriptorsOf(t, w.packFile)
	for i := range ds {
		if ds[i].GovernedWrite != nil && r.cap == "" && w.chosen(ds[i]) {
			b, err := binding.FromDescriptor(&ds[i])
			if err != nil {
				t.Fatal(err)
			}
			r.cap, r.connectorRef, r.command = b.CapabilityID, b.ConnectorRef, b.Operation
			r.family, r.minTier = string(ds[i].GovernedWrite.SlotKey.Family), string(ds[i].GovernedWrite.MinConnectorTier)
			r.remedy = ds[i].GovernedWrite.Archetype == "COMPENSATING"
		}
	}
	bindingRaw, kind, targetName := rcvBindingFile(t, r.command)
	r.kind = kind
	r.subject = kind + ":" + r.recordID

	// The admitted intent the decisions are made on, with its resolved subject, as the Interpreter and the intake store it (the decision documents name intent int_synth01).
	doc := `{"intent_id":"int_synth01","tenant_id":"` + rcvTenant + `","correlation_id":"` + rcvCorr + `","version":1,"status":"VALIDATED","intent_node":"` + r.intentNode + `"}`
	if _, err := admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch, subject_ref)
		VALUES ($1, 'int_synth01', 1, $2, $3, $4, $5::jsonb, 1, $6)`, rcvTenant, r.intentNode, rcvIntentHash, rcvCorr, doc, r.subject); err != nil {
		t.Fatalf("admit the intent: %v", err)
	}

	// The target: its own binary and database, and the connector over the binding.
	r.tg = rcvStartTarget(t, rcvTargetModule(t, targetName), rcvTenant)
	targetURL := r.tg.URL
	if r.overWire {
		if r.px, err = wire.New(r.tg.URL); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.px.Close)
		targetURL = r.px.URL()
	}
	targets := map[string]effectsource.Target{targetName: {BaseURL: targetURL, ReadTokenFile: r.tg.ReadFile, WriteTokenFile: r.tg.WriteFile, HTTP: &http.Client{}}}
	var kinds struct {
		Kinds map[string]string `json:"kinds"`
	}
	_ = json.Unmarshal(bindingRaw, &kinds)
	for _, name := range kinds.Kinds { // the binding's other targets are configured and never reached: this rig writes and reads one target only
		if _, ok := targets[name]; !ok {
			targets[name] = effectsource.Target{BaseURL: "http://127.0.0.1:9", ReadTokenFile: r.tg.ReadFile, HTTP: &http.Client{}}
		}
	}
	r.conn, err = effectsource.Build(rcvTenant, bindingRaw, targets)
	if err != nil {
		t.Fatal(err)
	}
	route, effects, err := newGovernedRoute(ds, r.conn)
	if err != nil || route == nil {
		t.Fatalf("route %v %v", route, err)
	}

	// Signing: core-execution's receipts, core-outcome's verdicts, the other Record identities, the grant HMAC and the qualification key.
	execRing := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, execRing)
	outRing := rcvOutcomeRing(t, admin)
	signers := recordsig.All(t, admin, "rcv06", map[string]chain.Signer{executionWriter: execRing, outcomeIdentity: outRing})
	r.keys = sigtest.Synthetic("rcv06", rcvGrantKey)
	qs, qv := rcvQualKeys(t)
	r.adm = rcvProvisionQualification(t, admin, dsn, qs, r.connectorRef, r.command, r.cap)

	// The Execution side, as the composition builds it.
	parts := &executionParts{Receipts: execRing, ExecutionPools: map[string]*pgxpool.Pool{rcvTenant: r.pools["execution_rw"]}, OutcomePools: map[string]*pgxpool.Pool{rcvTenant: r.pools["outcome_rw"]}}
	stepParams, err := stepParamPolicyFromPack(packRaw)
	if err != nil {
		t.Fatal(err)
	}
	var reval controller.Revalidator = route
	if r.wrapReval != nil {
		reval = r.wrapReval(rcvBuilt{clk: r.clk, gen: gen, signers: signers, dsn: dsn}, route)
	}
	env := envMap{EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3"}
	side, err := buildExecutionSide(Env{Getenv: env.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}, parts, executionSeams{Clock: r.clk, IDs: gen, Keys: r.keys.Authoriser(), QualKeys: qv,
		Dispatcher: route, Revalidator: reval, Intents: rcvIntents{}, Plans: r, StepParams: stepParams, Verifier: rcvNoVerifier{}, Bindings: r, Circuits: r.circuits})
	if err != nil || len(side.Gaps) > 0 {
		t.Fatalf("execution side: %v %v", err, side)
	}
	r.ctl = side.Controllers[rcvTenant]

	// The Outcome verifier, as buildVerifier assembles it, and the governed wrapper, as completeGovernedOutcome does.
	served, err := newServedOutcomes([][]byte{packRaw})
	if err != nil {
		t.Fatal(err)
	}
	outcomes := served.packs[0]
	readers, err := outcomes.effectReaders(effectsOfPack(effects, outcomes))
	if err != nil {
		t.Fatal(err)
	}
	checker := receiptsig.Checker{Keys: receiptKeys(execRing)}
	outRec := &chain.Appender{Clock: r.clk, IDs: gen, Signers: signers}
	v, err := outcomeverifier.New(outcomeverifier.Config{Clock: r.clk, Waiter: rcvWaiter{r.clk}, IDs: gen, Targets: readers,
		Store:  &store.Store{Pool: r.pools["outcome_rw"], Clock: r.clk, IDs: gen, Rec: outRec, RollbackTimeout: 5 * time.Second},
		Signer: verdictSigner{ring: outRing}, Authenticity: checker, Scope: outcomes.scope,
		Budget: outcomeverifier.ReadBudget{Backoffs: []time.Duration{time.Second, 2 * time.Second}, MaxPages: 3}})
	if err != nil {
		t.Fatal(err)
	}
	requests, gaps := buildOutcomeRequests(parts, outcomeRequestSeams{Signatures: checker, Outcomes: served, IDs: gen, Alarms: outcomeAlarms(parts, r.clk, gen, outRec, 5*time.Second)})
	if requests == nil {
		t.Fatalf("requests: %v", gaps)
	}
	inner := verifierport.Port{Verifier: tenantVerifiers{by: map[string]*outcomeverifier.Verifier{rcvTenant: v}, timeout: time.Minute}, Requests: requests, Clock: r.clk, Waiter: rcvWaiter{r.clk}}
	gp := governedOutcomeParts(t, r, outRec, execRing, gen, qv)
	wrapped := governedOutcome{Inner: inner, Caps: gp.caps, Tenants: gp.tenants, Timeout: time.Minute, Reader: r.conn, Clock: r.clk}

	// The governed gate over the pack, the exposure reader over the Trust login, and the slot view the composition plugs (A1437).
	r.gate = govGateDeclaring(t, poolExposureReader{Pools: map[string]*pgxpool.Pool{rcvTenant: r.pools["trust_rw"]}, Timeout: 5 * time.Second})
	r.gate.slots = nil
	r.trust = r.intake()
	plugGovernedSlots(r.trust, side.Slots)
	held, err := newHeldSlots(rcvTrustPack(t, w.packFile), nil, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	plugHeldSlots(r.trust, held, side.Slots)
	if r.gate.slots == nil {
		t.Fatal("plugGovernedSlots plugged no slot view")
	}
	if fam, ok := r.gate.families[r.cap]; r.remedy && (!ok || fam != r.family) {
		t.Fatalf("the gate's slot family %q; the descriptor's %q", fam, r.family)
	}
	if _, err := admin.Exec(ctx, `SELECT provision_exposure_envelope($1, $2, $3)`, rcvTenant, r.gate.limits.Limits.Unit, int64(500000000)); err != nil {
		t.Fatal(err)
	}
	keyDispatches, err := trustpg.NewKeyDispatches(rcvRecordDBs{rcvTenant: r.pools["record_read"]})
	if err != nil {
		t.Fatal(err)
	}
	if r.dispatches, err = trustport.NewDispatches(keyDispatches, orchestrator.PERDMaxDispatchesPerKey); err != nil {
		t.Fatal(err)
	}

	// The policy the grants are bound to is published, as the policy publisher would.
	policyHash := "sha256:" + strings.Repeat("4", 64)
	if err := testpg.PublishPolicyAt(t, admin, rcvTenant, rcvPolicy, "1.0", &policyHash, clock.System{}.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r.journal = journalport.Port{DB: r.pools["record_read"]}
	r.verifier = wrapped
	run, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab},
		orchestrator.Ports{Interpreter: r, Evidence: r, Trust: r, Explainer: r, Recorder: r, Admissions: r},
		orchestrator.WritePorts{Executor: side.Executor, Verifier: rcvArmed{r: r, inner: wrapped}, Journal: r.journal, Bindings: r},
		orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	r.run = run
	return r
}

// rcvOutcomeRing is core-outcome's SYNTHETIC verdict key, registered as the deploy step would.
func rcvOutcomeRing(t *testing.T, admin *pgxpool.Pool) *signing.Ring {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, outcomeIdentity+".ed25519.1.key")
	if err := os.WriteFile(p, []byte(strings.Repeat("5a", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	ring, err := signing.LoadRing(outcomeIdentity, dir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	for id, pub := range ring.PublicKeys() {
		if _, err := admin.Exec(rcvCtx(t), `SELECT key_register($1, 1, $2)`, outcomeIdentity, []byte(pub)); err != nil {
			t.Fatalf("register %s: %v", id, err)
		}
	}
	return ring
}

func rcvQualKeys(t *testing.T) (*sign.Signer, *qualsig.Verifier) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "qualification.hmac.1.key")
	if err := os.WriteFile(p, []byte(strings.Repeat("b2", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	s, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	v, err := qualsig.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	return s, v
}

// rcvProvisionQualification provisions a signed tier A record of the connector command, as the operator would (REQ-EXE-010).
func rcvProvisionQualification(t *testing.T, admin *pgxpool.Pool, dsn string, s *sign.Signer, connectorRef, command, capability string) *pgxpool.Pool {
	t.Helper()
	lag := int64(120)
	now := clock.System{}.Now().UTC()
	rec := contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: connectorRef, Command: command, Tier: contracts.ConnectorQualificationRecordV1TierA,
		QualifiedAt: contracts.CommonV1Timestamp(now.Add(-time.Hour).Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp(now.Add(48 * time.Hour).Format(time.RFC3339)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64))}
	raw, err := s.Seal(rec)
	if err != nil {
		t.Fatal(err)
	}
	adminLogin := testpg.EmitterLogin(t, admin, dsn, rcvTenant, "admin")
	if _, err := adminLogin.Exec(rcvCtx(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
		t.Fatalf("provision: %v", err)
	}
	// TRU-21: a synthetic GOVERNED setting for the capability (a SYNTHETIC tenant needs no evidence), made through the control plane's one function. Each grant the stand-in issues is bound to it (bindGrantToMode).
	if _, err := adminLogin.Exec(rcvCtx(t), `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_rcv06', now())`, capability); err != nil {
		t.Fatalf("seed the mode setting: %v", err)
	}
	return adminLogin
}

type rcvRecordDBs map[string]*pgxpool.Pool

func (d rcvRecordDBs) For(tenantID string) (trustpg.TxBeginner, error) {
	p, ok := d[tenantID]
	if !ok {
		return nil, errors.New("no record login")
	}
	return p, nil
}

type rcvIntents struct{}

func (rcvIntents) LatestIntentHash(_ context.Context, g controller.Grant) (string, error) {
	return g.IntentHash, nil
}

// rcvNoVerifier fills the Execution side's pass-through seam; the runner is given the real verifier below.
type rcvNoVerifier struct{}

func (rcvNoVerifier) Verify(context.Context, orchestrator.Session, string, string) (contracts.EnumsV1Verdict, error) {
	return "", errors.New("not this seam")
}

// rcvArmed arms the fault the test asked for just before the next verification (the fault's timing), then verifies through the real wrapper. It changes no answer.
type rcvArmed struct {
	r     *rcvRig
	inner orchestrator.Verifier
}

func (a rcvArmed) Verify(ctx context.Context, s orchestrator.Session, decisionID, grantID string) (contracts.EnumsV1Verdict, error) {
	a.r.mu.Lock()
	f := a.r.beforeOnce
	a.r.beforeOnce = nil
	a.r.mu.Unlock()
	if f != nil {
		f()
	}
	return a.inner.Verify(ctx, s, decisionID, grantID)
}

type rcvGovernedParts struct {
	caps    map[string]governedCap
	tenants map[string]governedTenant
}

// governedOutcomeParts is completeGovernedOutcome's per-tenant assembly over the rig's own keys (the production builder loads them from settings): the grant's facts, the original write of the
// remedy, the finding writer over the connector's find_effect, the slot settler and the qualification horizons.
func governedOutcomeParts(t *testing.T, r *rcvRig, outRec *chain.Appender, execRing *signing.Ring, gen *ids.Generator, qv *qualsig.Verifier) rcvGovernedParts {
	t.Helper()
	pk := rcvTrustPack(t, r.write.packFile)
	caps, gap, err := governedCaps(Env{}, func(Env) (*trustpack.Pack, error) { return pk, nil })
	if err != nil || gap {
		t.Fatalf("caps %v %v", gap, err)
	}
	outPool, exePool, rr := r.pools["outcome_rw"], r.pools["execution_rw"], r.pools["record_read"]
	exeRec := &chain.Appender{Clock: r.clk, IDs: gen, Signers: map[string]chain.Signer{executionWriter: execRing}}
	w, err := effectfinding.New(effectfinding.Config{Clock: r.clk, Reader: r.conn, Store: &store.FindingStore{Pool: outPool, Reader: rr, Rec: outRec, RollbackTimeout: 5 * time.Second,
		Watcher: &postremedy.Writer{Pool: outPool, Reader: rr, Rec: outRec, Clock: r.clk, IDs: gen, RollbackTimeout: 5 * time.Second}}})
	if err != nil {
		t.Fatal(err)
	}
	return rcvGovernedParts{caps: caps, tenants: map[string]governedTenant{rcvTenant: {
		Facts:     grantFacts{Reader: store.Reader{Pool: outPool}, Pool: outPool},
		Originals: planOriginals{Pool: exePool},
		Findings:  w,
		Settler:   &slotsettle.Settler{TenantID: rcvTenant, Pool: exePool, Reader: rr, Rec: exeRec, RollbackTimeout: 5 * time.Second},
		Horizons:  &qualstore.Reader{Pool: exePool, Verifier: qv},
	}}}
}

// rcvTrustPack is the verified pack whose compiled file is packFile, loaded through its own manifest.
func rcvTrustPack(t *testing.T, packFile string) *trustpack.Pack {
	t.Helper()
	p, err := packload.Load(psrcPacks(), strings.TrimSuffix(packFile, "_v1.json")+"/manifest.v3.json", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := trustpack.LoadVerifiedWithLimits(p.Pack, p.ActionGraphs, p.Limits)
	if err != nil {
		t.Fatal(err)
	}
	return pk
}

// rcvIssue is the stand-in's grant: a real signed decision-grant v2 on the slot the gate asked, recorded with its ALLOW decision as trust_rw would.
func (r *rcvRig) rcvIssue(ctx context.Context, ttl time.Duration) (string, string, error) {
	r.mu.Lock()
	r.n++
	n := r.n
	r.mu.Unlock()
	letter := string(rune('a' + n))
	key, err := slotkey.Derive(r.family, r.subject)
	if err != nil {
		return "", "", err
	}
	tok, err := r.conn.VersionToken(ctx, rcvTenant, r.subject)
	r.mu.Lock()
	if err == nil {
		r.lastTok = tok
	} else if r.forceAllow && r.lastTok != "" {
		tok, err = r.lastTok, nil // test 5: the target is unavailable; the defective late grant carries the version its decision last read
	}
	r.mu.Unlock()
	if err != nil {
		return "", "", fmt.Errorf("version token: %w", err)
	}
	params := r.write.params(r.subject)
	ph, err := crypto.HashOf(params)
	if err != nil {
		return "", "", err
	}
	now := r.clk.Now()
	g := controller.Grant{SchemaVersion: "2.0", GrantID: "grt_rcv" + letter, DecisionID: "dec_rcv" + letter, PrincipalID: rcvUser, IntentHash: rcvIntentHash,
		CapabilityID: r.cap, TargetRef: r.subject, ParamsHash: ph, EvidenceSetHash: "sha256:" + strings.Repeat("2", 64), PlanHash: "sha256:" + strings.Repeat("3", 64), PlanStep: 1,
		TargetVersions: []controller.TargetVersion{{ResourceRef: r.subject, Source: r.versionSource(), VersionToken: tok}}, PolicyVersion: rcvPolicy + "@" + r.policyVersion, PackVersion: r.packVersion,
		NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(ttl).Format(time.RFC3339), Nonce: "n_rcv" + letter, SingleUse: true, TenantID: rcvTenant, CorrelationID: rcvCorr,
		SlotKey: key, SlotEpoch: 1}
	if r.grantAs != nil {
		r.grantAs(&g)
	}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", "", err
	}
	sig, err := r.keys.SignWith(rcvGrantKey, crypto.GrantV2SigningMessage(canon))
	if err != nil {
		return "", "", err
	}
	tp := r.pools["trust_rw"]
	if _, err := tp.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', $4, '[]', 'k1', 'aa')`,
		g.DecisionID, rcvTenant, testpg.DecisionDocJSON(g.DecisionID, rcvTenant, g.IntentHash, g.PolicyVersion, g.CorrelationID), g.IntentHash); err != nil {
		return "", "", fmt.Errorf("record decision: %w", err)
	}
	if _, err := tp.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value) VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`,
		g.GrantID, rcvTenant, g.DecisionID, g.Nonce, string(canon), rcvPolicy, g.ExpiresAt, rcvGrantKey, sig); err != nil {
		return "", "", fmt.Errorf("record grant: %w", err)
	}
	// TRU-21: the stand-in binds each grant to the capability's mode setting as the Writer does, so E6b finds the binding it asks for. Without a setting nothing dispatches (fail closed).
	if err := bindGrantToMode(ctx, tp, rcvTenant, g.GrantID, r.cap); err != nil {
		return "", "", err
	}
	// The original write the remedy corrects, as the planner stores it with the decision (A1338).
	facts, _ := json.Marshal(map[string]string{intake.OriginalKeyFact: "idem_rcvorig", intake.OriginalCorrelationFact: "corr_rcvorig", intake.OriginalCapabilityFact: r.cap,
		intake.OriginalTargetRefFact: r.subject, intake.OriginalMagnitudeFact: fmt.Sprint(r.write.amount)})
	if _, err := tp.Exec(ctx, `INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts, sla_phase) VALUES ($1, $2, $3::jsonb, '{}', $4::jsonb, 'RUNNING')`,
		rcvTenant, g.DecisionID, `["`+r.cap+`"]`, string(facts)); err != nil {
		return "", "", fmt.Errorf("record plan inputs: %w", err)
	}
	r.mu.Lock()
	r.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: 1, CapabilityID: r.cap, Registered: true, AdapterExists: true, Params: params, TimeoutMS: 3000, Conditional: true,
		GovernedWrite: true, ConnectorRef: r.connectorRef, ConnectorCommand: r.command, MinConnectorTier: r.minTier, RevalidationReads: []string{"subject_resource.status"},
		KeyFields: controller.KeyFields{SubjectRef: r.subject, LogicalAction: "REMEDY_ONCE", ReasonCode: "SYNTHETIC_RCV", PolicyScope: rcvPolicy, LogicalResolutionEpoch: "1"}}
	r.grants = append(r.grants, g.GrantID)
	r.mu.Unlock()
	return g.GrantID, g.DecisionID, nil
}

// Plan is the Binder's plan source (E5): the step the stand-in stored with the grant.
func (r *rcvRig) Plan(_ context.Context, g controller.Grant) (controller.PlanStep, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.plans[g.GrantID]
	if !ok {
		return controller.PlanStep{}, fmt.Errorf("no plan for %s", g.GrantID)
	}
	return p, nil
}

func (r *rcvRig) Lookup(context.Context, orchestrator.Session, string) (orchestrator.Admission, error) {
	return orchestrator.Admission{EventType: "INPUT_RECEIVED", TenantID: rcvTenant, PrincipalID: rcvUser, CorrelationID: rcvCorr, RequestID: rcvTurn.RequestID}, nil
}
func (r *rcvRig) Interpret(context.Context, orchestrator.Session, orchestrator.Turn) (orchestrator.Interpretation, error) {
	return orchestrator.Interpretation{Kind: orchestrator.Admitted, IntentRef: rcvIntent}, nil
}
func (r *rcvRig) Read(context.Context, orchestrator.Session, string) (orchestrator.EvidenceRef, error) {
	return orchestrator.EvidenceRef{SnapshotID: "evs_rcvsix"}, nil
}
func (r *rcvRig) Explain(context.Context, orchestrator.Session, string) (orchestrator.Explanation, error) {
	return orchestrator.Explanation{Text: "The entry was put right."}, nil
}
func (r *rcvRig) AppendChange(_ context.Context, _ orchestrator.Session, c orchestrator.Change) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.changes = append(r.changes, c)
	return nil
}

// Bound is the Trust adapter's binding check over the stand-in's own decision storage.
func (r *rcvRig) Bound(ctx context.Context, s orchestrator.Session, b orchestrator.Binding) error {
	var n int
	if err := r.admin.QueryRow(ctx, `SELECT count(*) FROM decision_grant g JOIN decision_record d ON d.tenant_id = g.tenant_id AND d.decision_id = g.decision_id
		WHERE g.tenant_id = $1 AND g.grant_id = $2 AND g.decision_id = $3 AND d.outcome = 'ALLOW' AND g.json ->> 'correlation_id' = $4 AND g.json ->> 'principal_id' = $5`,
		s.TenantID, b.GrantID, b.DecisionID, b.CorrelationID, s.PrincipalID).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return orchestrator.ErrNotBound
	}
	return nil
}

func (r *rcvRig) states() []orchestrator.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []orchestrator.State
	for _, c := range r.changes {
		out = append(out, c.To)
	}
	return out
}

func (r *rcvRig) count(q string, args ...any) int {
	r.t.Helper()
	var n int
	if err := r.admin.QueryRow(rcvCtx(r.t), q, args...).Scan(&n); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// events is the Record of the correlation, read as the Record reader (record_read).
func (r *rcvRig) events() []string {
	r.t.Helper()
	rows, err := r.pools["record_read"].Query(rcvCtx(r.t), `SELECT (body::jsonb->>'event_type') || ' ' || object_ref FROM record_read_chain_t() WHERE correlation_id = $1 ORDER BY seq`, rcvCorr)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (r *rcvRig) has(eventType, objectRef string) int {
	n := 0
	for _, e := range r.events() {
		if e == eventType+" "+objectRef || (objectRef == "" && strings.HasPrefix(e, eventType+" ")) {
			n++
		}
	}
	return n
}

// outage arms the target's own unavailability for the next verification: every read of the target fails for a few real seconds (AGENT-12).
func (r *rcvRig) outageBeforeVerify(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.beforeOnce = func() { r.tg.arm(r.t, id, "target_db_unavailable", r.subject, map[string]int64{"duration_ms": 6000}) }
}

// bindGrantToMode binds the grant a stand-in issued to version 1 of the capability's setting, as trust_rw does (migration 0201); the rig made the setting.
func bindGrantToMode(ctx context.Context, tp *pgxpool.Pool, tenant, grantID, capability string) error {
	if _, err := tp.Exec(ctx, `INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ($1, $2, $3, '', 1, 'GOVERNED')`, tenant, grantID, capability); err != nil {
		return fmt.Errorf("bind the grant to its mode setting: %w", err)
	}
	return nil
}

// rcvBuilt is what the rig has built when it composes the Execution side.
type rcvBuilt struct {
	clk     *rcvClock
	gen     *ids.Generator
	signers map[string]chain.Signer
	dsn     string
}

// on makes the record the subject of the next grant.
func (r *rcvRig) on(record string) { r.recordID, r.subject = record, r.kind+":"+record }

// another is a fresh SYNTHETIC record of the target, a copy of the failed one the rig starts with; the next grant is for it.
func (r *rcvRig) another() string {
	r.t.Helper()
	ref, _ := r.tg.bench(r.t, http.MethodPost, "/control/v1/subjects", map[string]any{"template": rcvRecordID})["subject_ref"].(string)
	id, ok := strings.CutPrefix(ref, r.kind+":")
	if !ok {
		r.t.Fatalf("the target gave the subject %q", ref)
	}
	r.on(id)
	return id
}

func (r *rcvRig) verdictOf(t *testing.T, grantID string) string {
	t.Helper()
	v, err := r.verifier.Verify(rcvCtx(t), rcvSession, "dec_"+strings.TrimPrefix(grantID, "grt_"), grantID)
	if err != nil {
		t.Fatal(err)
	}
	return string(v)
}

// rcvHash is a well-formed SYNTHETIC hash.
func rcvHash(n int) string { return fmt.Sprintf("sha256:%064x", n) }

// rcvRecordOf is the record of a target reference (kind:record).
func rcvRecordOf(subject string) string { _, record, _ := strings.Cut(subject, ":"); return record }

// versionSource is the evidence source the grant's target version came from. A rig that wraps the revalidator reads the pack's primary source fresh at E7 and finds that version there; the others name the connector.
func (r *rcvRig) versionSource() string {
	if r.wrapReval != nil {
		return firstPackID(r4Load(r.t).Primary)
	}
	return r.connectorRef
}
