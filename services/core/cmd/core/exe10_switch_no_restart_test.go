package main

// EXE-10 (REQ-EXE-008, REQ-OPS-002, PUS-06; INV-03, INV-17): a change of a tenant's kill switch is seen by the running core with no restart, in either direction. One Trust half and one Execution
// half are built once, before the switch moves, and the same objects are asked throughout: with the switch off a write is granted and dispatched; with it on T3 says no, no GRANT_ISSUED is written,
// an unspent grant is voided and nothing reaches the target; with it off again a new grant is issued and dispatched. The switch is moved only by controlplane.Switch, the code behind the
// operator's route.
// Real: a migrated PostgreSQL with the tenant's own logins; T3's Writes as buildWritesInput composes it; the Decision Record writer behind its production adapter; the Execution side as
// buildExecutionSide composes it (newRCVRig); the synthetic target's own binary behind a proxy whose log says what reached it. A stand-in answers the plan and intent reads, and the evidence facts
// are fixed: neither is under test. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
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
	swtCorr     = "corr_swtadmin1"
	swtLifetime = time.Hour
)

// swtWorld is the running core of this test: built once, never rebuilt when the switch moves.
type swtWorld struct {
	*rcvRig
	writes intake.Writes              // T3, as composed
	record *trustport.RecorderAdapter // T15, the production adapter over the real writer
	sw     *controlplane.Switch       // the operator's control plane
	asked  int
}

// swtBegin opens the tenant's own trust_rw transactions.
type swtBegin struct{ pool *pgxpool.Pool }

func (b swtBegin) Begin(ctx context.Context, tenantID string) (pgx.Tx, error) {
	if tenantID != rcvTenant {
		return nil, errors.New("no login for this tenant")
	}
	return b.pool.Begin(ctx)
}

// swtFacts gives the SYNTHETIC facts of a request: the freeze gate's own permission, the slot of the governed write and the version the target has now.
type swtFacts struct{ r *rcvRig }

func (s swtFacts) Facts(ctx context.Context, r intake.RecordRequest) (trustport.RecordFacts, error) {
	f := trustport.RecordFacts{PolicyID: rcvPolicy, EvidenceSetHash: "sha256:" + strings.Repeat("2", 64)}
	for _, st := range r.Steps {
		perm, err := reconcile.NewFreezeGate(nil).PermitTarget(false, st.CapabilityID, st.TargetRef)
		if err != nil {
			return trustport.RecordFacts{}, err
		}
		tok, err := s.r.conn.VersionToken(ctx, rcvTenant, st.TargetRef)
		if err != nil {
			return trustport.RecordFacts{}, err
		}
		f.Steps = append(f.Steps, trustport.RecordStepFacts{Permission: perm, Slot: &trustport.SlotFacts{Family: s.r.family, Epoch: 1},
			TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: contracts.CommonV1ResourceRef(st.TargetRef), Source: contracts.CommonV1PackId(firstPackID(r4Load(s.r.t).Primary)), VersionToken: tok}}})
	}
	return f, nil
}

func newSwtWorld(t *testing.T) *swtWorld {
	t.Helper()
	w := &swtWorld{rcvRig: newRCVRig(t, rcvOverWire)}
	in := tiIn(t)
	in.Tenants, in.Pools, in.Timeout = []string{rcvTenant}, map[string]*pgxpool.Pool{rcvTenant: w.pools["trust_rw"]}, 5*time.Second
	var err error
	if w.writes, err = buildWritesInput(in); err != nil || w.writes == nil {
		t.Fatalf("T3's Writes: %v %v", w.writes, err)
	}
	gate, err := modeGateWith(capPack(t), w.clk, heldCustody(t, w.admin, rcvTenant)) // A2017: a real tenant's GOVERNED stands only on a held key custody
	if err != nil {
		t.Fatal(err)
	}
	gen := ids.New(w.clk, nil)
	if w.record, err = trustport.NewRecorderAdapter(trustport.RecorderConfig{RateLimits: &rateLimitsStub{}, Modes: gate, Begin: swtBegin{w.pools["trust_rw"]}, Facts: swtFacts{w.rcvRig}, Signer: w.keys,
		Appender: &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.Local("rcv06", nil, trustRecordIdentity)}, Clock: w.clk, IDs: gen, // the key newRCVRig registered under the same label
		Entropy: bytes.NewReader(bytes.Repeat([]byte("synthetic entropy, not a secret; "), 64)), GrantLifetime: swtLifetime, RecordLifetime: swtLifetime, TxTimeout: 10 * time.Second}); err != nil {
		t.Fatal(err)
	}
	w.sw = w.brakes(t)
	// The tenant chose the console, so its GOVERNED is not held for want of a destination (A2121).
	adm := w.adm
	setHandoff(t, adm, &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.Local("rcv06", nil, "admin")}, rcvTenant, swtCorr, 0, toConsole)
	return w
}

// request is the intake's record request of one decision on the admitted intent, over the named sealed snapshot (another snapshot is another input, A186).
func (w *swtWorld) request(t *testing.T, snapshot string, d decide.Decision) intake.RecordRequest {
	t.Helper()
	now := w.clk.Now().Unix()
	bb, err := decide.NewBasisBuilder("synthetic@1.0", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := bb.RecordEvidence(snapshot, []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: now - 30, Source: "synthetic.source", AgeSeconds: 30, EffectiveLimitSeconds: 300,
		LimitSetBy: decide.LimitByTrustProfile}}); err != nil {
		t.Fatal(err)
	}
	if err := bb.RecordPolicy([]decide.PolicyRuleVersion{{RuleID: "r_permit", PolicyID: rcvPolicy, Version: "1.0"}}); err != nil {
		t.Fatal(err)
	}
	if d, err = bb.Attach(d); err != nil {
		t.Fatal(err)
	}
	digest, err := bb.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return intake.RecordRequest{TenantID: rcvTenant, CorrelationID: rcvCorr, PrincipalID: rcvUser, IntentID: "int_synth01", IntentHash: rcvIntentHash, IntentVersion: 1, Decision: d, Evaluated: bb, BasisDigest: digest}
}

// swtPlanHash is a synthetic plan hash with letters in it: the Record refuses a payload text with a long run of digits.
const swtPlanHash = "sha256:a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3"

// swtWrite is one write the test asks Trust for: its record request, and the stored plan step its grant binds (E5).
type swtWrite struct {
	req  intake.RecordRequest
	plan controller.PlanStep
}

// newWrite is an authorised governed write on a subject of its own, so each has its own slot and idempotency key.
func (w *swtWorld) newWrite(t *testing.T) swtWrite {
	t.Helper()
	w.asked++
	w.another()
	params := map[string]any{"original_ref": w.recordID, "amount_minor": rcvAmount, "reason_code": "SYNTHETIC_RCV"}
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
	req := w.request(t, fmt.Sprintf("evs_swt%d", w.asked), allow)
	req.PlanHash = swtPlanHash
	req.PlanPath = &intake.PlanPath{GraphVersion: "1.0.0", IntentNode: "synth.intent", Nodes: []string{"synthetic_write"}}
	req.Steps = []intake.RecordStep{{PlanStep: 0, CapabilityID: w.cap, TargetRef: w.subject, ParamsHash: ph}}
	return swtWrite{req: req, plan: controller.PlanStep{PlanHash: swtPlanHash, Step: 0, CapabilityID: w.cap, Registered: true, AdapterExists: true, Params: params, TimeoutMS: 3000, Conditional: true,
		GovernedWrite: true, ConnectorRef: w.connectorRef, ConnectorCommand: w.command, MinConnectorTier: "A", RevalidationReads: []string{"subject_resource.status"},
		KeyFields: controller.KeyFields{SubjectRef: w.subject, LogicalAction: "REMEDY_ONCE", ReasonCode: "SYNTHETIC_RCV", PolicyScope: rcvPolicy, LogicalResolutionEpoch: "1"}}}
}

// granted records the write's decision through Trust and returns its grant.
func (w *swtWorld) granted(t *testing.T, wr swtWrite) string {
	t.Helper()
	res, err := w.record.Record(rcvCtx(t), wr.req)
	if err != nil || len(res.GrantIDs) != 1 {
		t.Fatalf("Trust's record: %+v, %v; want one grant", res, err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.plans[res.GrantIDs[0]] = wr.plan
	return res.GrantIDs[0]
}

func (w *swtWorld) enabled(t *testing.T) bool {
	t.Helper()
	on, err := w.writes.Enabled(rcvCtx(t), rcvTenant)
	if err != nil {
		t.Fatalf("T3's read of the switch: %v", err)
	}
	return on
}

// dispatched executes the grant and requires the target's acknowledgement and its one effect.
func (w *swtWorld) dispatched(t *testing.T, when, grantID string) {
	t.Helper()
	before := w.tg.effects(t)
	out, err := w.ctl.Execute(rcvCtx(t), rcvTenant, grantID)
	if err != nil || out.Void != "" || out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged {
		t.Fatalf("%s: %+v, %v; want the write dispatched and acknowledged", when, out, err)
	}
	if n := w.eventsOf(t, "DISPATCH_ATTEMPTED", grantID); n != 1 {
		t.Fatalf("%s: %d DISPATCH_ATTEMPTED of the grant; want 1", when, n)
	}
	if n := w.tg.effects(t); n != before+1 {
		t.Fatalf("%s: the target holds %d effects; want %d", when, n, before+1)
	}
}

func (w *swtWorld) eventsOf(t *testing.T, eventType, objectRef string) int {
	t.Helper()
	return w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2 AND ($3 = '' OR object_ref = $3)`, rcvTenant, eventType, objectRef)
}

// EXE-10's done_when: on, then off, seen by the running core, with no restart in either direction.
func TestEXE10TheRunningCoreStopsAndResumesDispatchWithTheTenantsSwitchAndNoRestart(t *testing.T) {
	w := newSwtWorld(t)
	start := w.tg.effects(t)

	// Off: a write is granted and dispatched. A second grant is issued and kept unspent.
	if !w.enabled(t) {
		t.Fatal("T3 says writes are disabled while the switch is off")
	}
	w.dispatched(t, "before the switch", w.granted(t, w.newWrite(t)))
	unspent := w.granted(t, w.newWrite(t))
	stopped := w.newWrite(t)

	// On: nothing is rebuilt.
	if err := w.sw.Set(rcvCtx(t), rcvTenant, swtCorr, ifOperator); err != nil {
		t.Fatalf("set the switch: %v", err)
	}
	issued, attempts := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", "")
	if w.enabled(t) {
		t.Error("switch on: T3 still says writes are enabled")
	}
	if res, err := w.record.Record(rcvCtx(t), stopped.req); !errors.Is(err, trustrecorder.ErrWritesDisabled) || len(res.GrantIDs) != 0 {
		t.Errorf("switch on: Trust's record %+v, %v; want ErrWritesDisabled and no grant (PUS-06)", res, err)
	}
	reached := len(w.px.Entries())
	out, err := w.ctl.Execute(rcvCtx(t), rcvTenant, unspent)
	if err != nil || out.Void != controller.VoidWritesDisabled || out.Receipt != nil {
		t.Errorf("switch on: the unspent grant's run %+v, %v; want it voided WRITES_DISABLED", out, err)
	}
	if n := w.eventsOf(t, "REVALIDATION_PASSED", unspent); n != 0 {
		t.Errorf("switch on: %d REVALIDATION_PASSED of the unspent grant; want it stopped at E6, before any read of the target", n)
	}
	if n := w.eventsOf(t, "GRANT_VOIDED", unspent); n != 1 {
		t.Errorf("switch on: %d GRANT_VOIDED of the unspent grant; want 1", n)
	}
	if i, a, c := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""), len(w.px.Entries()); i != issued || a != attempts || c != reached {
		t.Fatalf("switch on: GRANT_ISSUED %d to %d, DISPATCH_ATTEMPTED %d to %d, requests at the target %d to %d; want no change", issued, i, attempts, a, reached, c)
	}

	// Off again: still nothing is rebuilt. The write Trust refused is now granted and dispatched; the voided grant stays dead (INV-03).
	if err := w.sw.Clear(rcvCtx(t), rcvTenant, swtCorr, ifPerson()); err != nil {
		t.Fatalf("clear the switch: %v", err)
	}
	if !w.enabled(t) {
		t.Error("switch cleared: T3 still says writes are disabled")
	}
	w.dispatched(t, "after the clear", w.granted(t, stopped))
	if out, err := w.ctl.Execute(rcvCtx(t), rcvTenant, unspent); err != nil || out.Receipt != nil || w.eventsOf(t, "DISPATCH_ATTEMPTED", unspent) != 0 {
		t.Errorf("after the clear: the voided grant's run %+v, %v; want no receipt and no dispatch", out, err)
	}
	if n := w.eventsOf(t, "KILL_SWITCH_CHANGED", rcvTenant); n != 2 {
		t.Errorf("%d KILL_SWITCH_CHANGED events; want 2, the set and the clear", n)
	}
	if got := w.tg.effects(t) - start; got != 2 {
		t.Errorf("the target holds %d new effects; want 2: one write before the switch and one after the clear", got)
	}
	if _, err := chain.Verify(rcvCtx(t), w.admin, rcvTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}
