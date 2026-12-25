package main

// RES-02, RES-04 (REQ-RES-002, REQ-RES-004; INV-11, INV-16, INV-20; EC-E16; US-14 in part; A793, A794): the intake over the Recorder this process composes, on a real PostgreSQL. A contradiction,
// and a confirmed compensation, of the target write their freeze row in the transaction of the decision that found them. The rule set, the evidence mapping and the routing are the real pack's; the
// ports of the other steps are small doubles. All data is SYNTHETIC.

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	evidencereconciler "github.com/Noemai-org/noema/services/core/evidence/reconciler"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	reconcileradapter "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/reconciler"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	fzTenant, fzOther = "ten_aa", "ten_bb"
	fzPrincipal       = "usr_01J9X3ABCDEFGHJKMNPQRSTVWX"
	fzSnapshot        = "evs_synth01"
	fzCorrelation     = "corr_ABC123"
	fzHash            = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	fzTurn            = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b50"
	fzSecondTurn      = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b51"
	fzThirdTurn       = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b52"
)

var fzNow = time.Unix(1_800_000_000, 0).UTC()

// fzReads is the Record's per-tenant read login over real pools.
type fzReads map[string]*pgxpool.Pool

func (r fzReads) For(tenant string) (reconstruct.TxBeginner, error) {
	p, ok := r[tenant]
	if !ok {
		return nil, errors.New("no login")
	}
	return p, nil
}

// fzPorts are the ports of the steps that are not under test: an admitted read of the one target, everything allowed, and a policy that refuses, so an evaluation T10 lets on ends in a REJECT.
type fzPorts struct {
	intent     intake.AdmittedIntent
	capability string
	content    string // the content digest of the evidence, as the Evidence port gives it
}

func (p *fzPorts) Get(context.Context, string, string, int) (intake.AdmittedIntent, error) {
	return p.intent, nil
}
func (p *fzPorts) LatestVersion(context.Context, string, string) (int, error) {
	return p.intent.Version, nil
}
func (p *fzPorts) Verify(context.Context, intake.AdmittedIntent) error { return nil }
func (p *fzPorts) NeedsWrite(context.Context, intake.AdmittedIntent) (bool, error) {
	return p.capability != "", nil
}
func (p *fzPorts) Enabled(context.Context, string) (bool, error) { return true, nil }
func (p *fzPorts) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{ID: p.capability, Registered: true, RoleAllowed: true}, p.capability != "", nil
}
func (p *fzPorts) Check(_ context.Context, _, id, _ string) (intake.Capability, error) {
	return intake.Capability{ID: id, Registered: true, RoleAllowed: true}, nil
}
func (p *fzPorts) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return nil, nil
}
func (p *fzPorts) InScope(context.Context, string, string) (bool, error) { return true, nil }
func (p *fzPorts) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return true, nil
}
func (p *fzPorts) ScopedCandidates(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return intake.TargetCandidates{}, errors.New("not asked")
}
func (p *fzPorts) OwnsTarget(context.Context, string, string, intake.AdmittedIntent) (bool, error) {
	return true, nil
}
func (p *fzPorts) SnapshotFreshness(context.Context, string, string) (intake.SnapshotEvidence, error) {
	return intake.SnapshotEvidence{IntentID: p.intent.IntentID, IntentVersion: p.intent.Version, ConfirmationBindingEvidenceHash: p.content, Items: []intake.SourceItem{{Status: contracts.EnumsV1FactStatusKNOWN,
		Freshness: decide.Freshness{EvidenceID: "evd_a", EffectiveAt: fzNow.Unix() - 30, Source: fzPack.FreshnessSource, AgeSeconds: 30, EffectiveLimitSeconds: 900, LimitSetBy: decide.LimitBySource}}}}, nil
}
func (p *fzPorts) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return intake.PolicyEvaluation{Effect: policy.Reject, ReasonCode: policy.NoPermittingRule, Rules: []decide.PolicyRuleVersion{{RuleID: fzPack.PolicyRule, PolicyID: fzPack.Policy, Version: "3.1"}}}, nil
}
func (p *fzPorts) Facts(context.Context, intake.RecordRequest) (trustport.RecordFacts, error) {
	return trustport.RecordFacts{PolicyID: fzPack.Policy, EvidenceSetHash: fzHash}, nil
}

// fzUnused are the ports an evaluation of this file never reaches; a call panics.
type fzUnused struct {
	intake.Clocks
	intake.Confirmations
	intake.Planner
	intake.Dispatches
}

type fzSnapshots struct{ s reconcileradapter.Sealed }

func (f fzSnapshots) Sealed(_ context.Context, tenant, id string) (reconcileradapter.Sealed, error) {
	if tenant != f.s.TenantID || id != f.s.SnapshotID {
		return reconcileradapter.Sealed{}, reconcileradapter.ErrNotFound
	}
	return f.s, nil
}

// fzReconciler is the real T10 adapter over one sealed snapshot of the three sources, which say what the named case of the scenario holds.
func fzReconciler(t *testing.T, name string) intake.Reconciler {
	t.Helper()
	v := tiVerified(t)
	rs, m := tiParts(t, v)
	items := fzPack.Cases[name]
	if len(items) != 3 {
		t.Fatalf("the scenario has no case %q of three sources", name)
	}
	payloads := fixedPayloads{}
	base := evidencereconciler.Config{RuleSet: rs, Mapping: m, Payloads: payloads}
	s := reconcileradapter.Sealed{TenantID: fzTenant, SnapshotID: fzSnapshot, SealedAt: fzNow}
	var pairs []snapshot.Pair
	for i, item := range items {
		it := layer.Item{EvidenceID: "evd_" + string(rune('a'+i)), PayloadHash: fzHash, Status: contracts.EnumsV1FactStatusKNOWN, Source: item.Source, ReadAt: fzNow, EffectiveAt: fzNow.Add(-10 * time.Minute), EffectiveFreshnessSeconds: 900}
		payloads[it.EvidenceID] = item.Payload
		s.Items, s.EvidenceIDs, pairs = append(s.Items, it), append(s.EvidenceIDs, it.EvidenceID), append(pairs, snapshot.Pair{EvidenceID: it.EvidenceID, PayloadHash: it.PayloadHash})
	}
	var err error
	if s.EvidenceSetHash, err = snapshot.SetHash(pairs); err != nil {
		t.Fatal(err)
	}
	cl, err := reconcileradapter.ReconcilerAt(base)(fzNow)
	if err != nil {
		t.Fatal(err)
	}
	got, err := cl.Classify(tiDeadline(t), fzTenant, s.Items)
	if err != nil {
		t.Fatal(err)
	}
	s.Classification, s.ReconciliationID = got.Classification, got.ReconciliationID
	_, doc, err := trustLimitsOf(v)
	if err != nil {
		t.Fatal(err)
	}
	pack := limitsPack{reasons: map[reconcile.Classification]string{}, allowed: *doc.AllowedUnderFreeze}
	for _, e := range *doc.EscalationReasons {
		c, _ := reconcile.ParseClassification(string(e.Classification))
		pack.reasons[c] = e.ReasonCode
	}
	a, err := reconcileradapter.New(reconcileradapter.Config{Snapshots: fzSnapshots{s}, Classifiers: reconcileradapter.ReconcilerAt(base), Pack: pack, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

type fzWorld struct {
	admin   *pgxpool.Pool
	dsn     string
	reads   fzReads
	in      decisionInputs
	ports   *fzPorts
	service *intake.Service
}

// newFzWorld composes the Recorder as the process does (buildDecisions over the inputs decisionInputsFrom makes) on a migrated database, with two tenants.
func newFzWorld(t *testing.T, rec intake.Reconciler) *fzWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(tiDeadline(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := &fzWorld{admin: admin, dsn: dsn, reads: fzReads{}}
	logins := trustBegin{}
	for _, tenant := range []string{fzTenant, fzOther} {
		if _, err := admin.Exec(tiDeadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tenant); err != nil {
			t.Fatal(err)
		}
		logins[tenant] = testpg.TenantLogin(t, admin, dsn, "trust_rw", tenant)
		w.reads[tenant] = testpg.TenantLogin(t, admin, dsn, "record_read", tenant)
	}
	seed, err := hex.DecodeString(strings.Repeat("c3", 32)) // decEnv's SYNTHETIC key
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(tiDeadline(t), `SELECT key_register('core-trust', 1, $1)`, []byte(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))); err != nil {
		t.Fatal(err)
	}
	w.ports = &fzPorts{intent: intake.AdmittedIntent{TenantID: fzTenant, IntentID: "int_01J9X3", Version: 2, IntentNode: fzPack.IntentNode, IntentHash: fzHash, CorrelationID: fzCorrelation,
		PrincipalID: fzPrincipal, TargetRef: fzPack.Target, View: decide.IntentView{Version: 2}}}
	if w.in, err = decisionInputsFrom(trustWiringIn{Env: decEnv(t, map[string]string{EnvTrustTxTimeoutMS: "20000", EnvTrustRecordLifetimeMS: "80000"}), Clock: clock.NewManual(fzNow), Pack: decPack(t), Signer: decKeys(t),
		Begin: logins, Facts: w.ports, RecordReads: w.reads}); err != nil {
		t.Fatal(err)
	}
	w.compose(t, rec)
	return w
}

func (w *fzWorld) compose(t *testing.T, rec intake.Reconciler) {
	t.Helper()
	parts, err := buildDecisions(w.in)
	if err != nil || parts.Recorder == nil {
		t.Fatalf("the composed Recorder: %v %v", parts.Gaps, err)
	}
	u := &fzUnused{}
	p := w.ports
	w.service = &intake.Service{Clock: clock.NewManual(fzNow), PackVersion: fzPack.PackVersion, Ports: intake.Ports{Intents: p, Writes: p, Capabilities: p, Scope: p, Authority: p, Candidates: p, Ownership: p,
		Evidence: p, Reconciler: rec, Policies: p, Clocks: u.Clocks, Confirmations: u.Confirmations, Planner: u.Planner, Dispatches: u.Dispatches, Recorder: parts.Recorder}}
	w.service.Ports.Clocks, w.service.Ports.Confirmations, w.service.Ports.Planner, w.service.Ports.Dispatches = u, u, u, u
}

func (w *fzWorld) evaluate(t *testing.T, turn string) intake.Result {
	t.Helper()
	r, err := w.service.Evaluate(tiDeadline(t), intake.Request{Session: intake.Session{TenantID: fzTenant, PrincipalID: fzPrincipal, Role: string(session.RoleEndUser)}, CorrelationID: fzCorrelation, IntentRef: "int_01J9X3@2",
		EvidenceSnapshotID: fzSnapshot, TurnID: turn})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (w *fzWorld) chain(t *testing.T, tenant string) []chain.Row {
	t.Helper()
	rows, err := chain.ReadChain(tiDeadline(t), w.reads[tenant])
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func fzTypes(rows []chain.Row) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.EventType)
	}
	return strings.Join(out, ",")
}

func fzPayload(t *testing.T, rows []chain.Row) map[string]any {
	t.Helper()
	i := slices.IndexFunc(rows, func(r chain.Row) bool { return r.EventType == "CONTRADICTION_FREEZE_SET" })
	if i < 0 || rows[i].Payload == nil {
		t.Fatalf("no CONTRADICTION_FREEZE_SET in %s", fzTypes(rows))
	}
	var p map[string]any
	if err := json.Unmarshal([]byte(*rows[i].Payload), &p); err != nil {
		t.Fatal(err)
	}
	if rows[i].WrittenBy != "core-trust" || rows[i].CorrelationID != fzCorrelation {
		t.Errorf("the freeze row is written by %q in %q", rows[i].WrittenBy, rows[i].CorrelationID)
	}
	return p
}

const (
	fzFrozenChain  = "STATE_RECONCILED,CONTRADICTION_FREEZE_SET,DECISION_MADE"
	fzRefusedChain = "STATE_RECONCILED,CONTRADICTION_FREEZE_SET,POLICY_EVALUATED,DECISION_MADE,TRUST_REFUSED" // T11 refused it (TRU-08, TRU-14)
)

// fzCited is the evidence of a freeze row as the rule set names it, `<evidence ID>/<entity>`: the row holds the two parts apart.
func fzCited(payload map[string]any) []string {
	items, _ := payload["evidence"].([]any)
	out := []string{}
	for _, it := range items {
		cited, _ := it.(map[string]any)
		out = append(out, fmt.Sprintf("%v/%v", cited["evidence_id"], cited["entity"]))
	}
	return out
}

// REQ-RES-002, INV-20, A793: the sources disagree, the decision is an ESCALATE and the freeze row stands before it on the chain, with the rule, the pair and the evidence of the real rule set.
func TestAContradictionWritesItsFreezeRowWithTheDecisionThroughTheComposedCore(t *testing.T) {
	w := newFzWorld(t, fzReconciler(t, "contradiction"))
	r := w.evaluate(t, fzTurn)
	if r.Decision.Outcome() != decide.Escalate || r.DecisionID == "" || len(r.GrantIDs) != 0 {
		t.Fatalf("outcome %s, decision %q, grants %v; want a recorded ESCALATE with no grant", r.Decision.Outcome(), r.DecisionID, r.GrantIDs)
	}
	rows := w.chain(t, fzTenant)
	if got := fzTypes(rows); got != fzFrozenChain {
		t.Fatalf("events %s, want %s", got, fzFrozenChain)
	}
	p := fzPayload(t, rows)
	if p["cause"] != "CONTRADICTION" || p["target_ref"] != fzPack.Target || p["rule_id"] == "" || p["ruleset_id"] == "" {
		t.Errorf("payload %v", p)
	}
	labels, _ := p["labels"].([]any)
	evidence := fzCited(p)
	if len(labels) != 1 || labels[0] != fzPack.ContradictionLabel || !slices.Contains(evidence, fzPack.ContradictionEvidence[0]) || !slices.Contains(evidence, fzPack.ContradictionEvidence[1]) {
		t.Errorf("labels %v evidence %v; want the pair that disagreed and both its ends", labels, evidence)
	}
	if n, err := chain.Verify(tiDeadline(t), w.admin, fzTenant); err != nil || n != 3 {
		t.Errorf("chain verify: %d %v", n, err)
	}
	if got := fzTypes(w.chain(t, fzOther)); got != "" { // INV-11
		t.Errorf("the other tenant sees %s", got)
	}
}

// A794: a confirmed compensation writes a row of its own cause, whatever the decision is; here a write the freeze blocks is refused and gets no grant.
func TestAConfirmedCompensationWritesAFreezeRowOfItsOwnCauseThroughTheComposedCore(t *testing.T) {
	rs, _ := tiParts(t, tiVerified(t))
	w := newFzWorld(t, fzCompensated{rs})
	w.ports.capability = fzPack.Capability
	r := w.evaluate(t, fzTurn)
	if r.Decision.Outcome() != decide.Escalate || len(r.GrantIDs) != 0 || r.Decision.Reasons()[0].String() != "TARGET_FROZEN" {
		t.Fatalf("outcome %s %v, grants %v; want ESCALATE TARGET_FROZEN", r.Decision.Outcome(), r.Decision.Reasons(), r.GrantIDs)
	}
	rows := w.chain(t, fzTenant)
	if got := fzTypes(rows); got != fzFrozenChain {
		t.Fatalf("events %s, want %s", got, fzFrozenChain)
	}
	if p := fzPayload(t, rows); p["cause"] != fzPack.CompensationCause || p["target_ref"] != fzPack.Target {
		t.Errorf("payload %v, want the cause %s", p, fzPack.CompensationCause)
	}
}

// A794: the row does not wait for an escalation. A read whose target was compensated goes past T10 to a refusal by policy, and that decision carries the row as well.
func TestARefusalAfterAConfirmedCompensationCarriesTheFreezeRowThroughTheComposedCore(t *testing.T) {
	rs, _ := tiParts(t, tiVerified(t))
	w := newFzWorld(t, fzCompensated{rs})
	if r := w.evaluate(t, fzTurn); r.Decision.Outcome() != decide.Reject || r.DecisionID == "" {
		t.Fatalf("outcome %s, decision %q; want a recorded REJECT", r.Decision.Outcome(), r.DecisionID)
	}
	rows := w.chain(t, fzTenant)
	if got := fzTypes(rows); got != fzRefusedChain {
		t.Fatalf("events %s, want %s", got, fzRefusedChain)
	}
	if p := fzPayload(t, rows); p["cause"] != fzPack.CompensationCause {
		t.Errorf("payload %v, want the cause %s", p, fzPack.CompensationCause)
	}
}

// REQ-RES-001: sources that agree, and sources that leave the outcome unknown, freeze nothing.
func TestAReconciliationThatDoesNotFreezeWritesNoFreezeRowThroughTheComposedCore(t *testing.T) {
	for name, want := range map[string]string{"agreement": "STATE_RECONCILED,POLICY_EVALUATED,DECISION_MADE,TRUST_REFUSED", "an unknown outcome": "STATE_RECONCILED,DECISION_MADE"} { // an unknown outcome is decided before any policy is asked
		w := newFzWorld(t, fzReconciler(t, name))
		if r := w.evaluate(t, fzTurn); r.DecisionID == "" {
			t.Fatalf("%s: %s was not recorded: %v", name, r.Decision.Outcome(), r.Trace)
		}
		if got := fzTypes(w.chain(t, fzTenant)); got != want {
			t.Errorf("%s: events %s, want %s", name, got, want)
		}
	}
}

// A replay of the turn returns the stored decision; another turn about the same target is a new decision and finds the open row: one row in both cases.
func TestTheOpenFreezeRowIsNotWrittenAgainThroughTheComposedCore(t *testing.T) {
	w := newFzWorld(t, fzReconciler(t, "contradiction"))
	first, again := w.evaluate(t, fzTurn), w.evaluate(t, fzTurn)
	if again.DecisionID != first.DecisionID || fzTypes(w.chain(t, fzTenant)) != fzFrozenChain {
		t.Fatalf("a replay gave %s after %s: %s", again.DecisionID, first.DecisionID, fzTypes(w.chain(t, fzTenant)))
	}
	if next := w.evaluate(t, fzSecondTurn); next.DecisionID == "" || next.DecisionID == first.DecisionID {
		t.Fatalf("the second turn gave decision %q", next.DecisionID)
	}
	if got := fzTypes(w.chain(t, fzTenant)); got != fzFrozenChain+",STATE_RECONCILED,DECISION_MADE" {
		t.Errorf("events %s, want one freeze row for the two decisions", got)
	}
}

// PERD 32.4, INV-16: a freeze the Record cannot answer for stops the decision: UNKNOWN, no grant, nothing written.
func TestADecisionWhoseFreezeCannotBeReadIsNotRecordedThroughTheComposedCore(t *testing.T) {
	rec := fzReconciler(t, "contradiction")
	w := newFzWorld(t, rec)
	for name, reads := range map[string]reconstruct.TenantDBs{"no Record reads": nil, "no login for the tenant": fzReads{fzOther: w.reads[fzOther]}} {
		w.in.RecordReads = reads
		w.compose(t, rec)
		if r := w.evaluate(t, fzTurn); r.Decision.Outcome() != decide.Unknown || r.DecisionID != "" || len(r.GrantIDs) != 0 {
			t.Errorf("%s: outcome %s, decision %q", name, r.Decision.Outcome(), r.DecisionID)
		}
		if got := fzTypes(w.chain(t, fzTenant)); got != "" {
			t.Errorf("%s: events %s, want none", name, got)
		}
	}
}

// A1966 (REQ-RES-002, INV-20): an operator cleared the target. The next decision on the same facts writes no freeze row, and one on other facts writes a new one. The derived freeze is not the row: while
// the classification says so, a write on the target is refused in both cases.
func TestAnOperatorsClearingHoldsUntilTheEvidenceDiffersThroughTheComposedCore(t *testing.T) {
	rs, _ := tiParts(t, tiVerified(t))
	w := newFzWorld(t, fzCompensated{rs})
	w.ports.capability, w.ports.content = fzPack.Capability, "sha256:"+strings.Repeat("a", 64)
	frozen := func(turn, want string) {
		t.Helper()
		if r := w.evaluate(t, turn); r.Decision.Outcome() != decide.Escalate || len(r.GrantIDs) != 0 || r.Decision.Reasons()[0].String() != "TARGET_FROZEN" {
			t.Fatalf("outcome %s %v, grants %v; want ESCALATE TARGET_FROZEN", r.Decision.Outcome(), r.Decision.Reasons(), r.GrantIDs)
		}
		if got := fzTypes(w.chain(t, fzTenant)); got != want {
			t.Fatalf("events %s, want %s", got, want)
		}
	}
	frozen(fzTurn, fzFrozenChain)
	set := w.chain(t, fzTenant)[1]
	tx, err := testpg.EmitterLogin(t, w.admin, w.dsn, fzTenant, "admin").Begin(tiDeadline(t))
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(fzNow)
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, w.admin, "freeze-operator", nil, "admin")}
	if _, err := app.Append(tiDeadline(t), tx, chain.Event{TenantID: fzTenant, CorrelationID: fzCorrelation, WrittenBy: "admin", Actor: "admin:ops-synthetic", EventType: "CONTRADICTION_FREEZE_CLEARED", ObjectRef: set.EventID,
		Payload: map[string]any{"freeze_event_id": set.EventID, "decision_id": "dec_SYNTH0001", "cleared_by": "OPERATOR"}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(tiDeadline(t)); err != nil {
		t.Fatal(err)
	}
	cleared := fzFrozenChain + ",CONTRADICTION_FREEZE_CLEARED"
	frozen(fzSecondTurn, cleared+",STATE_RECONCILED,DECISION_MADE")
	w.ports.content = "sha256:" + strings.Repeat("b", 64)
	frozen(fzThirdTurn, cleared+",STATE_RECONCILED,DECISION_MADE,"+fzFrozenChain)
}
