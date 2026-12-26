package main

// EXE-10 (REQ-EXE-008, REQ-OPS-002, PUS-06; INV-03, INV-17): a change of a tenant's kill switch is seen by the running core with no restart, in either direction. One Trust half and one Execution
// half are built once, before the switch moves, and the same objects are asked throughout: with the switch off a write is granted and dispatched; with it on T3 says no, no GRANT_ISSUED is written,
// an unspent grant is voided and nothing reaches the target; with it off again a new grant is issued and dispatched. The switch is moved only by controlplane.Switch, the code behind the
// operator's route.
// Real: a migrated PostgreSQL with the tenant's own logins; T3's Writes as buildWritesInput composes it; the Decision Record writer behind its production adapter; the Execution side as
// buildExecutionSide composes it, asked through the worker's executor (newG2PWorld); the synthetic case target's own binary, whose command log says what reached it. A stand-in answers the
// plan and intent reads, and the evidence facts are fixed: neither is under test. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

const (
	swtOperator = "usr_swtadmin" // SYNTHETIC
	swtCorr     = "corr_swtadmin1"
	swtLifetime = time.Hour
)

// swtPerson is the operator with their own fresh sign-in: a certificate alone stops and never starts again (A2165, A2268).
func swtPerson(tokenID string) controlplane.Caller {
	return controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: swtOperator, Person: &controlplane.Person{TokenID: tokenID, MayClear: true, FreshSignIn: true}}
}

// swtWorld is the running core of this test: built once, never rebuilt when the switch moves.
type swtWorld struct {
	*g2pWorld
	writes      intake.Writes              // T3, as composed
	record      *trustport.RecorderAdapter // T15, the production adapter over the real writer
	sw          *controlplane.Switch       // the operator's control plane
	disposition string                     // the recorded ESCALATE the write decisions follow (A503)
	n           int
}

// swtBegin opens the tenant's own trust_rw transactions.
type swtBegin struct{ pool *pgxpool.Pool }

func (b swtBegin) Begin(ctx context.Context, tenantID string) (pgx.Tx, error) {
	if tenantID != g2pTenant {
		return nil, errors.New("no login for this tenant")
	}
	return b.pool.Begin(ctx)
}

// swtFacts gives the fixed SYNTHETIC facts of a request, with the freeze gate's own permission for each step.
type swtFacts struct{}

func (swtFacts) Facts(_ context.Context, r intake.RecordRequest) (trustport.RecordFacts, error) {
	f := trustport.RecordFacts{PolicyID: g2pPolicy, EvidenceSetHash: g2pHash(2)}
	for _, s := range r.Steps {
		perm, err := reconcile.NewFreezeGate(nil).PermitTarget(false, s.CapabilityID, s.TargetRef)
		if err != nil {
			return trustport.RecordFacts{}, err
		}
		f.Steps = append(f.Steps, trustport.RecordStepFacts{Permission: perm})
	}
	return f, nil
}

type swtLogins struct{ pool *pgxpool.Pool }

func (l swtLogins) For(tenantID string) (controlplane.Beginner, error) {
	if tenantID != g2pTenant {
		return nil, errors.New("no admin login for this tenant")
	}
	return l.pool, nil
}

func newSwtWorld(t *testing.T) *swtWorld {
	t.Helper()
	w := &swtWorld{g2pWorld: newG2PWorld(t)}
	signers := recordsig.Local("rcv04", nil, trustRecordIdentity, "admin") // the keys newG2PWorld registered under the same label
	gen := ids.New(w.trust.clk, nil)

	in := tiIn(t)
	in.Tenants, in.Pools, in.Timeout = []string{g2pTenant}, map[string]*pgxpool.Pool{g2pTenant: w.trust.pool}, 5*time.Second
	var err error
	if w.writes, err = buildWritesInput(in); err != nil || w.writes == nil {
		t.Fatalf("T3's Writes: %v %v", w.writes, err)
	}
	gate, err := modeGateOf(capPack(t), w.trust.clk)
	if err != nil {
		t.Fatal(err)
	}
	keys := w.trust.keys // the ring newG2PWorld's Execution side verifies
	if w.record, err = trustport.NewRecorderAdapter(trustport.RecorderConfig{RateLimits: &rateLimitsStub{}, Modes: gate, Begin: swtBegin{w.trust.pool}, Facts: swtFacts{}, Signer: keys,
		Appender: &chain.Appender{Clock: w.trust.clk, IDs: gen, Signers: signers}, Clock: w.trust.clk, IDs: gen, Entropy: bytes.NewReader(bytes.Repeat([]byte("synthetic entropy, not a secret; "), 64)),
		GrantLifetime: swtLifetime, RecordLifetime: swtLifetime, Escalation: trustrecorder.NewEscalationSet(tstCreate), TxTimeout: 10 * time.Second}); err != nil {
		t.Fatal(err)
	}
	w.sw = &controlplane.Switch{Logins: swtLogins{w.control},
		Appender: &chain.Appender{Clock: w.trust.clk, IDs: gen, Signers: signers}, Timeout: 10 * time.Second, Clock: w.trust.clk}

	reason, err := decide.Core("NOT_AUTHORIZED")
	if err != nil {
		t.Fatal(err)
	}
	unresolved, ok := decide.Admit(decide.IntentView{Version: 1, MaterialFlags: []string{"X"}}).Unresolved()
	if !ok {
		t.Fatal("the intent is not unresolved")
	}
	esc, err := unresolved.Escalate(reason)
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.record.Record(g2pCtx(t), w.request(t, "evs_swtdisp", esc))
	if err != nil {
		t.Fatalf("the disposition: %v", err)
	}
	w.disposition = res.DecisionID
	return w
}

// request is the intake's record request of one decision on the admitted intent, over the named sealed snapshot (another snapshot is another input, A186).
func (w *swtWorld) request(t *testing.T, snapshot string, d decide.Decision) intake.RecordRequest {
	t.Helper()
	now := w.trust.clk.Now().Unix()
	bb, err := decide.NewBasisBuilder("synthetic@1.0", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := bb.RecordEvidence(snapshot, []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: now - 30, Source: "synthetic.source", AgeSeconds: 30, EffectiveLimitSeconds: 300,
		LimitSetBy: decide.LimitByTrustProfile}}); err != nil {
		t.Fatal(err)
	}
	if err := bb.RecordPolicy([]decide.PolicyRuleVersion{{RuleID: "r_permit", PolicyID: g2pPolicy, Version: "1.0"}}); err != nil {
		t.Fatal(err)
	}
	if d, err = bb.Attach(d); err != nil {
		t.Fatal(err)
	}
	digest, err := bb.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return intake.RecordRequest{TenantID: g2pTenant, CorrelationID: g2pCorr, PrincipalID: g2pPrincipal, IntentID: g2pIntent, IntentHash: g2pHash(1), IntentVersion: 1, Decision: d, Evaluated: bb, BasisDigest: digest}
}

// swtPlanHash is a synthetic plan hash with letters in it: the Record refuses a payload text with a long run of digits.
const swtPlanHash = "sha256:a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3"

// swtWrite is one write the test asks Trust for: its record request, and the stored plan step its grant binds (E5).
type swtWrite struct {
	req  intake.RecordRequest
	plan controller.PlanStep
}

// newWrite is an authorised write on a subject of its own, so each has its own idempotency key.
func (w *swtWorld) newWrite(t *testing.T) swtWrite {
	t.Helper()
	w.n++
	subject := fmt.Sprintf("TXSW%d", w.n)
	target := packResourceKind + ":" + subject
	params := map[string]any{"transaction_ref": target, "reason_code": packReasons[0], "created_by_intent": g2pIntent, "epoch": int64(1)}
	ph, err := crypto.HashOf(params)
	if err != nil {
		t.Fatal(err)
	}
	resolved, ok := decide.Admit(decide.IntentView{Version: 1}).Resolved()
	if !ok {
		t.Fatal("the intent is not resolved")
	}
	allow, err := resolved.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
	if err != nil {
		t.Fatal(err)
	}
	req := w.request(t, fmt.Sprintf("evs_swt%d", w.n), allow)
	req.PlanHash, req.DispositionDecisionID = swtPlanHash, w.disposition
	req.PlanPath = &intake.PlanPath{GraphVersion: "1.0.0", IntentNode: "synth.intent", Nodes: []string{"synthetic_write"}}
	req.Steps = []intake.RecordStep{{PlanStep: 0, CapabilityID: tstCreate, TargetRef: target, ParamsHash: ph}}
	return swtWrite{req: req, plan: controller.PlanStep{PlanHash: swtPlanHash, Step: 0, CapabilityID: tstCreate, Registered: true, AdapterExists: true, Params: params, TimeoutMS: g2pDispatchMS,
		KeyFields: controller.KeyFields{SubjectRef: subject, LogicalAction: "ESCALATE_CASE", ReasonCode: packReasons[0], PolicyScope: g2pPolicy, LogicalResolutionEpoch: "1"}}}
}

// granted records the write's decision through Trust and returns its grant.
func (w *swtWorld) granted(t *testing.T, wr swtWrite) string {
	t.Helper()
	res, err := w.record.Record(g2pCtx(t), wr.req)
	if err != nil || len(res.GrantIDs) != 1 {
		t.Fatalf("Trust's record: %+v, %v; want one grant", res, err)
	}
	w.trust.mu.Lock()
	defer w.trust.mu.Unlock()
	w.trust.plans[res.GrantIDs[0]] = wr.plan
	return res.GrantIDs[0]
}

func (w *swtWorld) enabled(t *testing.T) bool {
	t.Helper()
	on, err := w.writes.Enabled(g2pCtx(t), g2pTenant)
	if err != nil {
		t.Fatalf("T3's read of the switch: %v", err)
	}
	return on
}

// dispatched executes the grant through the worker's executor and requires the target's acknowledgement.
func (w *swtWorld) dispatched(t *testing.T, when, grantID string) {
	t.Helper()
	before := len(w.tg.commands(t))
	run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), g2pTenant, grantID)
	if err != nil || run.Void != "" || !run.Acknowledged() {
		t.Fatalf("%s: run %+v, %v; want the write dispatched and acknowledged", when, run, err)
	}
	if n := w.eventsOf(t, "DISPATCH_ATTEMPTED", grantID); n != 1 {
		t.Fatalf("%s: %d DISPATCH_ATTEMPTED of the grant; want 1", when, n)
	}
	if n := len(w.tg.commands(t)); n <= before {
		t.Fatalf("%s: the target received no command", when)
	}
}

func (w *swtWorld) eventsOf(t *testing.T, eventType, objectRef string) int {
	t.Helper()
	return w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2 AND ($3 = '' OR object_ref = $3)`, g2pTenant, eventType, objectRef)
}

// EXE-10's done_when: on, then off, seen by the running core, with no restart in either direction.
func TestEXE10TheRunningCoreStopsAndResumesDispatchWithTheTenantsSwitchAndNoRestart(t *testing.T) {
	w := newSwtWorld(t)
	operator := controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: swtOperator}

	// Off: a write is granted and dispatched. A second grant is issued and kept unspent.
	if !w.enabled(t) {
		t.Fatal("T3 says writes are disabled while the switch is off")
	}
	w.dispatched(t, "before the switch", w.granted(t, w.newWrite(t)))
	unspent := w.granted(t, w.newWrite(t))

	// On: nothing is rebuilt.
	if err := w.sw.Set(g2pCtx(t), g2pTenant, swtCorr, operator); err != nil {
		t.Fatalf("set the switch: %v", err)
	}
	issued, attempts, commands := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""), len(w.tg.commands(t))
	if w.enabled(t) {
		t.Error("switch on: T3 still says writes are enabled")
	}
	stopped := w.newWrite(t)
	if res, err := w.record.Record(g2pCtx(t), stopped.req); !errors.Is(err, trustrecorder.ErrWritesDisabled) || len(res.GrantIDs) != 0 {
		t.Errorf("switch on: Trust's record %+v, %v; want ErrWritesDisabled and no grant (PUS-06)", res, err)
	}
	run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), g2pTenant, unspent)
	if err != nil || run.Void != string(controller.VoidWritesDisabled) || run.ReceiptID != "" {
		t.Errorf("switch on: the unspent grant's run %+v, %v; want it voided WRITES_DISABLED", run, err)
	}
	if n := w.eventsOf(t, "REVALIDATION_PASSED", unspent); n != 0 {
		t.Errorf("switch on: %d REVALIDATION_PASSED of the unspent grant; want it stopped at E6, before any read of the target", n)
	}
	if n := w.eventsOf(t, "GRANT_VOIDED", unspent); n != 1 {
		t.Errorf("switch on: %d GRANT_VOIDED of the unspent grant; want 1", n)
	}
	if i, a, c := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""), len(w.tg.commands(t)); i != issued || a != attempts || c != commands {
		t.Fatalf("switch on: GRANT_ISSUED %d to %d, DISPATCH_ATTEMPTED %d to %d, commands at the target %d to %d; want no change", issued, i, attempts, a, commands, c)
	}

	// Off again: still nothing is rebuilt. The write Trust refused is now granted and dispatched; the voided grant stays dead (INV-03).
	if err := w.sw.Clear(g2pCtx(t), g2pTenant, swtCorr, swtPerson("tok_swt1")); err != nil {
		t.Fatalf("clear the switch: %v", err)
	}
	if !w.enabled(t) {
		t.Error("switch cleared: T3 still says writes are disabled")
	}
	w.dispatched(t, "after the clear", w.granted(t, stopped))
	if run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), g2pTenant, unspent); err != nil || run.ReceiptID != "" || w.eventsOf(t, "DISPATCH_ATTEMPTED", unspent) != 0 {
		t.Errorf("after the clear: the voided grant's run %+v, %v; want no receipt and no dispatch", run, err)
	}
	if n := w.eventsOf(t, "KILL_SWITCH_CHANGED", g2pTenant); n != 2 {
		t.Errorf("%d KILL_SWITCH_CHANGED events; want 2, the set and the clear", n)
	}
	if got := len(w.tg.state(t).Cases); got != 2 {
		t.Errorf("the target holds %d cases; want 2: one write before the switch and one after the clear", got)
	}
	if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}
