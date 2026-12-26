package main

// The SYNTHETIC world of resend_question_test.go: one tenant, one admitted question, a state that can change between two reads, and the ports of the run. A write port records that it was
// asked and is never expected to be.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	explainerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/explainer"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

const (
	rqCorr       = "corr_synth01"
	rqIntentID   = "int_synth01"
	rqIntentRef  = rqIntentID + "@1"
	rqRequestID  = "00000000-0000-4000-8000-000000000001"
	rqSummary    = "SYNTHETIC summary."
	rqAdviceText = "SYNTHETIC advice."
	rqSlot       = "syn_subject"
	rqHash       = "sha256:00000000000000000000000000000000000000000000000000000000000000aa"
)

var rqSession = orchestrator.Session{TenantID: "ten_aa", PrincipalID: "usr_01"}

type rqWorld struct {
	clk        *clock.Manual
	state      reconcile.Classification // what the source would say now
	reads      []layer.Item
	classOf    map[string]reconcile.Classification // the class of the state each evidence item read
	sealed     map[string]snapshot.Input
	earlyReads int
	early      string // the snapshot sealed before the question
	asked      time.Time
	trusted    string // the snapshot Trust was asked to decide on
	decision   orchestrator.Decision
	recorded   intake.RecordRequest
	explained  string // the class the explanation was asked for
	stopped    string // where Trust stopped without a recorded decision
	attempts   []string
	events     []explanation.Event

	node, outcome string
	slots         map[string]string    // the question: its type, the subject, and no remedy asked for
	session       orchestrator.Session // rqSession with a role the node allows
	pack          *trustpack.Pack
	limits        limitsPack
	templates     explanation.Templates
	advice        map[string][]string
}

func newRQWorld(t *testing.T, templates explanation.Templates) *rqWorld {
	t.Helper()
	w := &rqWorld{clk: clock.NewManual(time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)), classOf: map[string]reconcile.Classification{}, sealed: map[string]snapshot.Input{}, pack: tiPack(t),
		templates: templates}
	var when trustpack.WriteWhen
	w.node, when = twWriteNode(t)
	w.slots = map[string]string{"question_type": "RESEND_ADVICE"}
	for _, s := range when.Slots {
		if s.Required && w.slots[s.Name] == "" {
			w.slots[s.Name] = "syn.subject:SY01"
		}
	}
	w.session = rqSession
	w.outcome, w.session.Role = rqNode(t, w.node)
	w.advice, _ = adviceOfPack(wpPackBytes(t))
	_, doc, err := trustLimitsOf(tiVerified(t))
	if err != nil || doc.EscalationReasons == nil {
		t.Fatalf("the pack's escalation reasons: %v", err)
	}
	w.limits = limitsPack{reasons: map[reconcile.Classification]string{}}
	for _, e := range *doc.EscalationReasons {
		c, _ := reconcile.ParseClassification(string(e.Classification))
		w.limits.reasons[c] = e.ReasonCode
	}
	return w
}

// rqNode is what the pack lists for the node: the outcome that explains a state, the first of its outcomes, and the first role its trust profile allows.
func rqNode(t *testing.T, node string) (outcome, role string) {
	t.Helper()
	var doc struct {
		Nodes []struct {
			ID       string   `json:"node_id"`
			Profile  string   `json:"trust_profile"`
			Outcomes []string `json:"outcome_definitions"`
		} `json:"intent_nodes"`
		Profiles []struct {
			ID        string `json:"profile_id"`
			Authority struct {
				Roles []string `json:"roles_allowed"`
			} `json:"authority"`
		} `json:"trust_profiles"`
	}
	if err := json.Unmarshal(wpPackBytes(t), &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc.Nodes {
		for _, p := range doc.Profiles {
			if n.ID == node && p.ID == n.Profile && len(n.Outcomes) > 0 && len(p.Authority.Roles) > 0 {
				return n.Outcomes[0], p.Authority.Roles[0]
			}
		}
	}
	t.Fatalf("the pack lists no outcome or no role for %s", node)
	return "", ""
}

// evidence is the tenant router over the real adapter and read ports, built as the composition builds it. Nothing listens at the source's address: each port is asked and gets no answer, and the
// stand-in recorder gives the item the state of the world at that moment.
func (w *rqWorld) evidence(t *testing.T) orchestrator.Evidence {
	t.Helper()
	a, err := eaSource(t).Adapter(standinsource.Parts{Pack: []byte(eaPack), Intents: rqStored{}, Reconciler: rqState{w}, Sealer: rqState{w}, Tx: rqState{w}, Rec: rqState{w}, Clock: w.clk, Cases: eaCases(t),
		MaxListBytes: 1 << 16, ReadTimeout: time.Second, SealTimeout: 5 * time.Second, Roles: standinsource.Roles{TransactionSlot: rqSlot, ResourceKind: "syn.subject", Primary: "acme.src.primary",
			Switch: "acme.src.switch", Destination: "acme.src.destination", Finality: "acme.src.final", Case: "acme.src.case", Complaint: "acme.src.case", CaseKind: "syn.case", ComplaintKind: "syn.complaint"}})
	if err != nil {
		t.Fatal(err)
	}
	return tenantEvidence{rqSession.TenantID: a}
}

func (w *rqWorld) runner(t *testing.T) *orchestrator.WriteRunner {
	t.Helper()
	whens, err := w.pack.WriteWhens()
	if err != nil {
		t.Fatal(err)
	}
	rule, err := trustport.NewPackWriteRule(whens)
	if err != nil {
		t.Fatal(err)
	}
	writes, err := trustport.NewWrites(rqOn{}, rule)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := trustpack.NewScope(w.pack)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := trustpack.NewAuthority(w.pack)
	if err != nil {
		t.Fatal(err)
	}
	p := rqTrust{w}
	svc := &intake.Service{Clock: w.clk, PackVersion: "1.0.0", Ports: intake.Ports{Intents: p, Writes: writes, Capabilities: p, Scope: scope, Authority: authority, Candidates: p, Ownership: p,
		Evidence: p, Reconciler: p, Policies: p, Clocks: p, Confirmations: p, Planner: p, Recorder: rqDecisions{w}, Dispatches: p}}
	_, forbidden, err := packTemplates(Env{})
	if err != nil {
		t.Fatal(err)
	}
	facts, err := syntheticFacts(Env{}, nil, "", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	source, err := rowreader.NewSource(rowreader.Config{Facts: facts, Label: "SYNTHETIC", CaseCapability: "syn.cap.case", NoWriteOutcome: w.outcome, Advice: w.advice, ExplainsHandoffs: unclearStates(), Locales: []string{"en-NG"}},
		rqDecisions{w}, rqNoSubject{}, localeFake{}, w.clk)
	if err != nil {
		t.Fatal(err)
	}
	ex, err := explanation.NewExplainer(explanation.Config{Templates: w.templates, Forbidden: forbidden, Facts: source, Recorder: rqDecisions{w}, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	trust := rqWatched{w, trustport.Port{Evaluator: svc, Intents: p, Records: rqNoWrites{w}, Stopped: func(outcome, at string, reasons []string, cause error) {
		w.stopped = fmt.Sprint(outcome, " at ", at, " ", reasons, " ", cause)
	}}}
	r, err := buildSurfaceRunner(Components{Ports: orchestrator.Ports{Interpreter: rqTurn{}, Evidence: w.evidence(t), Trust: trust, Explainer: explainerport.Port{Explainer: tenantExplainer{rqSession.TenantID: ex}},
		Recorder: rqTurn{}, Admissions: rqTurn{}}}, orchestrator.WritePorts{Executor: rqNoWrites{w}, Verifier: rqNoWrites{w}, Journal: rqNoWrites{w}, Bindings: rqNoWrites{w}})
	if err != nil || r == nil {
		t.Fatalf("the runner: %v, %v", r, err)
	}
	return r
}

// rqTurn is the turn's edge: the recorded input, the admitted question and the investigation's events.
type rqTurn struct{}

func (rqTurn) Interpret(context.Context, orchestrator.Session, orchestrator.Turn) (orchestrator.Interpretation, error) {
	return orchestrator.Interpretation{Kind: orchestrator.Admitted, IntentRef: rqIntentRef}, nil
}
func (rqTurn) AppendChange(context.Context, orchestrator.Session, orchestrator.Change) error {
	return nil
}
func (rqTurn) Lookup(_ context.Context, s orchestrator.Session, ref string) (orchestrator.Admission, error) {
	return orchestrator.Admission{EventType: "INPUT_RECEIVED", TenantID: s.TenantID, PrincipalID: s.PrincipalID, CorrelationID: rqCorr, RequestID: rqRequestID, ObjectRef: ref}, nil
}

// rqStored is the stored intent as the evidence reader sees it.
type rqStored struct{}

func (rqStored) Get(context.Context, string, int) (intentstore.Admitted, error) {
	return intentstore.Admitted{TenantID: rqSession.TenantID, IntentID: rqIntentID, Version: 1, CorrelationID: rqCorr,
		JSON: []byte(`{"principal":{"principal_id":"` + rqSession.PrincipalID + `"},"slots":{"` + rqSlot + `":{"status":"RESOLVED","resolved_ref":"syn.subject:SY01"}}}`)}, nil
}

// rqState is the evidence recorder, the classifier and the snapshot store: each read is a new item with the time and the state of that moment.
type rqState struct{ w *rqWorld }

func (s rqState) Record(_ context.Context, o layer.Observation) (layer.Item, error) {
	it := layer.Item{EvidenceID: fmt.Sprintf("evi_synth%02d", len(s.w.reads)+1), Status: contracts.EnumsV1FactStatusKNOWN, Source: o.Source, ReadAt: s.w.clk.Now(), EffectiveAt: s.w.clk.Now()}
	s.w.reads = append(s.w.reads, it)
	s.w.classOf[it.EvidenceID] = s.w.state
	return it, nil
}
func (s rqState) Classify(_ context.Context, _ string, items []layer.Item) (readseal.Classified, error) {
	return readseal.Classified{ReconciliationID: "rec_" + strings.TrimPrefix(items[0].EvidenceID, "evi_"), Classification: string(s.w.classOf[items[0].EvidenceID])}, nil
}
func (s rqState) Seal(_ context.Context, _ pgx.Tx, in snapshot.Input) (snapshot.Sealed, error) {
	id := fmt.Sprintf("evs_synth%02d", len(s.w.sealed)+1)
	s.w.sealed[id] = in
	return snapshot.Sealed{SnapshotID: id}, nil
}
func (rqState) Begin(context.Context) (pgx.Tx, error) { return rqTx{}, nil }

type rqTx struct{ pgx.Tx }

func (rqTx) Commit(context.Context) error   { return nil }
func (rqTx) Rollback(context.Context) error { return nil }

type rqOn struct{}

func (rqOn) Enabled(context.Context, string) (bool, error) { return true, nil }

// rqTrust is what the intake reads from its stores. The planner gives a write a step, so a question read as a write would show in the plan and in the grants.
type rqTrust struct{ w *rqWorld }

func (p rqTrust) Get(context.Context, string, string, int) (intake.AdmittedIntent, error) {
	return intake.AdmittedIntent{TenantID: rqSession.TenantID, IntentID: rqIntentID, Version: 1, IntentNode: p.w.node, IntentHash: rqHash, CorrelationID: rqCorr, PrincipalID: rqSession.PrincipalID,
		TargetRef: "syn.subject:SY01", Slots: p.w.slots, View: decide.IntentView{Version: 1}}, nil
}
func (rqTrust) LatestVersion(context.Context, string, string) (int, error)          { return 1, nil }
func (rqTrust) Verify(context.Context, intake.AdmittedIntent) error                 { return nil }
func (rqTrust) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) { return nil, nil }
func (rqTrust) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{}, false, nil
}
func (p rqTrust) Check(_ context.Context, _, id, _ string) (intake.Capability, error) {
	p.w.attempts = append(p.w.attempts, "capability "+id)
	return intake.Capability{ID: id}, nil
}
func (rqTrust) ScopedCandidates(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return intake.TargetCandidates{}, nil
}
func (rqTrust) OwnsTarget(context.Context, string, string, intake.AdmittedIntent) (bool, error) {
	return true, nil
}
func (p rqTrust) SnapshotFreshness(_ context.Context, _, id string) (intake.SnapshotEvidence, error) {
	p.w.trusted = id
	return intake.SnapshotEvidence{IntentID: rqIntentID, IntentVersion: 1, Items: []intake.SourceItem{{Status: contracts.EnumsV1FactStatusKNOWN, Freshness: decide.Freshness{EvidenceID: p.w.sealed[id].EvidenceIDs[0],
		EffectiveAt: p.w.clk.Now().Unix(), Source: "syn.src.state", EffectiveLimitSeconds: 60, LimitSetBy: decide.LimitBySource}}}}, nil
}
func (p rqTrust) Reconcile(_ context.Context, _, id string) (intake.Reconciliation, error) {
	c, _ := reconcile.ParseClassification(p.w.sealed[id].Classification)
	return intake.Reconciliation{Classification: c, Frozen: c == reconcile.ContradictoryState, EscalateReason: p.w.limits.EscalateReason(c), FactStatus: "KNOWN", Source: "syn.src.state",
		FreezeBasis: reconcile.NewFreezeBasis("syn.recon.rules@1", reconcile.Result{Classification: c, RuleID: "R1@1", Contributing: []string{"evi_synth01", "evi_synth02"}})}, nil
}
func (rqTrust) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return intake.PolicyEvaluation{Effect: policy.Permit, PermitMatched: true, Rules: []decide.PolicyRuleVersion{{RuleID: "rule_a", PolicyID: "syn.pol", Version: "1.0"}},
		Versions: []decide.PolicyVersionRef{{PolicyID: "syn.pol", Version: "1.0"}}}, nil
}
func (rqTrust) Applicable(context.Context, intake.ClockQuery) (intake.ClockSet, error) {
	return intake.ClockSet{}, nil
}
func (rqTrust) Route(context.Context, intake.ClockQuery, []clocks.Status) (intake.ClockRouting, error) {
	return intake.ClockRouting{}, nil
}
func (rqTrust) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return intake.Confirmation{Status: intake.ConfirmationNotRequired}, nil
}
func (p rqTrust) Plan(_ context.Context, r intake.PlanRequest) (intake.Plan, error) {
	if !r.WriteRequired {
		return intake.Plan{Hash: rqHash}, nil
	}
	p.w.attempts = append(p.w.attempts, "a write plan")
	return intake.Plan{Hash: rqHash, Steps: []intake.PlanStep{{CapabilityID: "syn.cap.write", TargetRef: "syn.subject:SY01", ParamsHash: rqHash}}}, nil
}
func (p rqTrust) Count(_ context.Context, k intake.DispatchKey) (intake.DispatchCount, error) {
	p.w.attempts = append(p.w.attempts, "a dispatch count for "+k.CapabilityID)
	return intake.DispatchCount{Limit: 1}, nil
}

// rqWatched keeps the decision the runner was given.
type rqWatched struct {
	w *rqWorld
	trustport.Port
}

func (r rqWatched) Decide(ctx context.Context, s orchestrator.Session, ref string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	d, err := r.Port.Decide(ctx, s, ref, e)
	r.w.decision = d
	return d, err
}

// rqDecisions is the Decision Record: the writer Trust records in (a grant for each step), the rows the explanation reads, and the explanation's own events.
type rqDecisions struct{ w *rqWorld }

func (d rqDecisions) Record(_ context.Context, r intake.RecordRequest) (intake.RecordResult, error) {
	d.w.recorded = r
	out := intake.RecordResult{DecisionID: "dec_synth01"}
	for i := range r.Steps {
		d.w.attempts = append(d.w.attempts, "a grant for "+r.Steps[i].CapabilityID)
		out.GrantIDs = append(out.GrantIDs, fmt.Sprintf("grt_synth%02d", i+1))
	}
	return out, nil
}
func (d rqDecisions) Read(_ context.Context, _, decisionID string) (rowreader.Rows, error) {
	d.w.explained = d.w.sealed[d.w.trusted].Classification
	return rowreader.Rows{DecisionID: decisionID, DecisionOutcome: string(d.w.recorded.Decision.Outcome()), CorrelationID: rqCorr, Classification: d.w.explained}, nil
}
func (d rqDecisions) AppendExplanation(_ context.Context, _ explanation.Subject, e explanation.Event) error {
	d.w.events = append(d.w.events, e)
	return nil
}

// rqNoSubject gives no subject fact: the rows above name no subject, so it is never asked.
type rqNoSubject struct{}

func (rqNoSubject) MovementFacts(context.Context, string, contracts.CommonV1ResourceRef) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem, error) {
	return nil, nil, nil
}

// rqNoWrites is every write port: being asked is the failure.
type rqNoWrites struct{ w *rqWorld }

func (n rqNoWrites) note(what string) error {
	n.w.attempts = append(slices.Clone(n.w.attempts), what)
	return fmt.Errorf("synthetic: %s was asked for", what)
}
func (n rqNoWrites) Execute(context.Context, orchestrator.Session, string) (orchestrator.Receipt, error) {
	return orchestrator.Receipt{}, n.note("execute")
}
func (n rqNoWrites) Verify(context.Context, orchestrator.Session, string, string) (contracts.EnumsV1Verdict, error) {
	return "", n.note("verify")
}
func (n rqNoWrites) Progress(context.Context, orchestrator.Session, string, string) (orchestrator.Progress, error) {
	return orchestrator.Progress{}, n.note("progress")
}
func (n rqNoWrites) Bound(context.Context, orchestrator.Session, orchestrator.Binding) error {
	return n.note("bound")
}
func (n rqNoWrites) Decision(context.Context, string, string) (trustport.DecisionRecord, error) {
	return trustport.DecisionRecord{}, n.note("a decision record")
}
func (n rqNoWrites) Grant(context.Context, string, string) (trustport.GrantRecord, error) {
	return trustport.GrantRecord{}, n.note("a grant record")
}
