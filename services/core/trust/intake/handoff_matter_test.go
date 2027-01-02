package intake

// EXE-18 (REQ-TRU-010, REQ-TRU-003, REQ-UI-003; INV-06, INV-12, AGENT-13; A1994, A2044): what an ESCALATE says of the matter it hands off. The target is named, masked, only when this very evaluation confirmed that
// the principal owns it and read its evidence. In every other case the console is told "not confirmed", with no target, candidate, count or guess. All data is SYNTHETIC.

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	mTarget    = "syn.item:TX88213"
	mMasked    = "syn.item:****8213"
	mRequested = "syn.cap.one"
)

// matterRig is one evaluation over T7 to T12 as they are built, with every port a fake.
type matterRig struct {
	t   *testing.T
	ev  *evaluation
	f7  *f7
	f   *fake
	cf  *clarFacts
	rec *clarRecorder
}

func newMatterRig(t *testing.T) *matterRig {
	t.Helper()
	cf := newClarFacts()
	ev, rec := clarEval(t, cf, []string{"counterparty"})
	m := &matterRig{t: t, ev: ev, f7: ev.svc.Ports.Candidates.(*f7), cf: cf, rec: rec}
	m.f = &fake{rec: Reconciliation{Classification: reconcile.RejectedConfirmed}, pol: decided(policy.Permit, ""), dispatch: DispatchCount{Limit: 1}}
	p := &ev.svc.Ports
	p.Capabilities, p.Reconciler, p.Policies, p.Clocks, p.Dispatches = m.f, m.f, m.f, m.f, m.f
	ev.snapshotID = t7Snapshot
	ev.intent.View, ev.intent.TargetRef, ev.intent.RequestedCapability = resolvedView(), mTarget, mRequested
	return m
}

func (m *matterRig) ambiguous() { m.ev.intent.View = ambiguousView() }

// matter runs the evaluation and returns what the one ESCALATE it records says.
func (m *matterRig) matter(reason string) HandoffMatter {
	m.t.Helper()
	var steps decide.Steps
	for i := range steps {
		steps[i] = func(context.Context) decide.StepResult { return decide.Continue() }
	}
	for s, fn := range map[decide.GateStep]decide.StepFunc{decide.T7TargetResolution: m.ev.t7, decide.T8BusinessOwnership: m.ev.t8, decide.T9Evidence: m.ev.t9, decide.T10Reconciliation: m.ev.t10,
		decide.T11Policy: m.ev.t11, decide.T12Clocks: m.ev.t12} {
		steps[s-1] = fn
	}
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res := m.ev.run(c, steps)
	if res.Decision.Outcome() != decide.Escalate || !slices.Contains(codes(res.Decision), reason) || len(m.rec.reqs) != 1 {
		m.t.Fatalf("%s %v (%s), %d recorded; want one recorded ESCALATE %s", res.Decision.Outcome(), codes(res.Decision), res.FailedBecause, len(m.rec.reqs), reason)
	}
	return m.rec.reqs[0].HandoffMatter
}

// Every way an evaluation can end in ESCALATE, and whether the console may name the target.
func TestEveryEscalateSaysWhetherItsTargetIsConfirmed(t *testing.T) {
	type rig = *matterRig
	due := ClockSet{AtRisk: quarterOf, Clocks: []ClockInstance{clockAt("syn.clock.breached", 0)}}
	for name, c := range map[string]struct {
		set       func(rig)
		reason    string
		confirmed bool
	}{
		"T7: no candidate":                {func(m rig) { m.ambiguous(); m.f7.cands.Ranked = nil }, "AMBIGUOUS_COUNTERPARTY", false},
		"T7: one candidate":               {func(m rig) { m.ambiguous(); m.f7.cands.Ranked = twoCandidates()[:1] }, "AMBIGUOUS_COUNTERPARTY", false},
		"T7: too many candidates":         {func(m rig) { m.ambiguous(); m.f7.cands.Disambiguation.MaxCandidates = 1 }, "AMBIGUOUS_COUNTERPARTY", false},
		"T7: asked as often as it may be": {func(m rig) { m.ambiguous(); m.cf.asked = ceilings.MaxClarificationRounds }, "ROUNDS_EXHAUSTED", false},
		"T7: Trust ranks another one": {func(m rig) {
			m.ev.svc.Ports.Candidates = &rankFake{f7: m.f7, tc: TargetCandidates{SetID: clSet, ReferenceSlot: "counterparty", Disambiguation: disambiguation(),
				Resolution: &candidaterank.Resolution{State: candidaterank.AutoResolved, ResolvedRef: "syn.item:TX99999"}}}
		}, "AMBIGUOUS_COUNTERPARTY", false},
		"T7: the options question has no text": {func(m rig) { m.ambiguous(); m.ev.svc.Questions = &askPack{} }, "AMBIGUOUS_COUNTERPARTY", false},
		"T7: a missing part with no question": {func(m rig) {
			m.f7.candErr = ErrCandidatesNotNeeded
			v := ambiguousView()
			v.RequiredSlots["counterparty"], v.RequiredSlots["amount"] = decide.SlotResolved, decide.SlotAbsent
			m.ev.intent.View, m.ev.intent.SlotOrder, m.ev.svc.Questions = v, []string{"amount"}, &askPack{slots: map[string]string{}}
		}, "MISSING_SLOT", false},
		"T9: the evidence was not read": {func(m rig) { m.ev.req.EvidenceUnavailable = true }, "INSUFFICIENT_EVIDENCE", false},
		"T9: a required source is down": {func(m rig) { m.f7.evid.RequiredUnavailable = true }, "INSUFFICIENT_EVIDENCE", false},
		"T9: an item is unavailable":    {func(m rig) { m.f7.evid.Items[1].Status = contracts.EnumsV1FactStatusUNAVAILABLE }, "INSUFFICIENT_EVIDENCE", false},
		"T9: an item is stale":          {func(m rig) { m.f7.evid.Items[1].Status = contracts.EnumsV1FactStatusSTALE }, "STALE_EVIDENCE", false},
		"T9: an item is past its limit": {func(m rig) { m.f7.evid.Items[0].Freshness.AgeSeconds = 61 }, "STALE_EVIDENCE", false},
		"T10: the record is unclear": {func(m rig) {
			m.f.rec = Reconciliation{Classification: reconcile.InsufficientEvidence, EscalateReason: tPackCode}
		}, tPackCode, false},
		"T10: the record contradicts": {func(m rig) {
			m.f.rec = Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true, EscalateReason: tPackCode}
		}, tPackCode, true},
		"T10: the target is frozen": {func(m rig) { m.f.rec.Frozen = true; m.ev.withCapability(tWriteCap) }, "TARGET_FROZEN", true},
		"T10: a frozen contradiction with no route": {func(m rig) {
			m.f.rec = Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true}
			m.ev.capability = nil
		}, "INSUFFICIENT_EVIDENCE", true},
		"T10: unclear evidence with no route": {func(m rig) { m.f.rec = Reconciliation{Classification: reconcile.InsufficientEvidence} }, "INSUFFICIENT_EVIDENCE", false},
		"T11: the policy":                     {func(m rig) { m.f.pol = decided(policy.Escalate, "syn.reason.synthetic") }, "syn.reason.synthetic", true},
		"T11: the governed gate":              {func(m rig) { m.governed() }, gHandoffReason, true},
		"T11: the capability is not enabled":  {func(m rig) { m.governed(); m.ev.svc.Governed = nil; m.ev.svc.Modes = &modesFake{} }, "CAPABILITY_NOT_ENABLED", true},
		"T12: a clock is routed": {func(m rig) {
			m.ev.now = tNow
			m.f.set, m.f.routing = due, ClockRouting{Escalate: true, ReasonCode: tPackCode}
		}, tPackCode, true},
		"T12: a breached clock is not":     {func(m rig) { m.ev.now = tNow; m.f.set = due }, "CLOCK_BREACHED_UNROUTED", true},
		"T12: nothing is runnable":         {func(m rig) { m.nothingRunnable() }, reasonNoRunnable, true},
		"T12: the dispatch budget is used": {func(m rig) { m.ev.withCapability(tWriteCap); m.f.dispatch.Used = 1 }, "DISPATCH_BUDGET_EXHAUSTED", true},
		"T12: the effect slot is held": {func(m rig) {
			m.governed()
			m.ev.svc.Governed, m.ev.svc.Slots = nil, &slotsFake{held: true}
		}, "INSUFFICIENT_EVIDENCE", true},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMatterRig(t)
			c.set(m)
			want := HandoffMatter{Unresolved: mRequested}
			if c.confirmed {
				want = HandoffMatter{Unresolved: mRequested, TargetConfirmed: true, TargetMasked: mMasked, EvidenceRef: t7Snapshot}
			}
			if got := m.matter(c.reason); got != want {
				t.Errorf("%+v, want %+v", got, want)
			}
		})
	}
}

// rankFake ranks a slot the understanding called resolved.
type rankFake struct {
	*f7
	tc TargetCandidates
}

func (r *rankFake) RankResolved(context.Context, string, string, AdmittedIntent) (TargetCandidates, error) {
	return r.tc, nil
}

// governedPlan plans the one governed step on the rig's target.
type governedPlan struct{}

func (governedPlan) Plan(context.Context, PlanRequest) (Plan, error) {
	return Plan{Hash: gPlanHash, Steps: []PlanStep{{CapabilityID: gCap, TargetRef: mTarget, ParamsHash: gParams, Magnitude: &PlanMagnitude{Value: 250000, Unit: "UNIT"}}}}, nil
}

func (m *matterRig) governed() {
	m.f.authorized, m.ev.first, m.ev.firstRead = []string{gCap}, []string{gCap}, true
	m.ev.late.needsWrite = true
	m.ev.svc.Ports.Planner, m.ev.svc.Ports.Capabilities = governedPlan{}, permitCaps{m.f}
	m.ev.svc.Governed = &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Escalate, ReasonCode: gHandoffReason}}
}

func (m *matterRig) nothingRunnable() {
	m.f.authorized = []string{capCase}
	m.ev.late.needsWrite = true
	m.ev.svc.Runnable = &runFake{}
	m.ev.svc.Handoffs = routedAlways{}
}

type routedAlways struct{}

func (routedAlways) Routed(context.Context, HandoffQuery) (bool, error) { return true, nil }

// The table above holds every place that makes an ESCALATE. A new one fails here until it has a row and says what its target is.
func TestEveryPlaceThatEscalatesHasARow(t *testing.T) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(i fs.FileInfo) bool { return !strings.HasSuffix(i.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, file := range pkgs["intake"].Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					name := ""
					switch f := call.Fun.(type) {
					case *ast.SelectorExpr:
						name = f.Sel.Name
					case *ast.Ident:
						name = f.Name
					}
					if name == "Escalate" || name == "Escalated" || name == "escalate" || name == "escalateCore" || name == "handOver" || name == "escalateEvidence" {
						got[fn.Name.Name]++
					}
				}
				return true
			})
		}
	}
	want := map[string]int{"t7Ask": 3, "askSlot": 1, "recordClarify": 1, "t9": 3, "escalateEvidence": 1, "t10": 4, "escalateCore": 1, "escalate": 1, "policyOutcome": 1, "governedGate": 1, "modeGate": 1, "t12": 2, "noRunnable": 1, "heldSlot": 1, "handOver": 1, "dispatchBudget": 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ESCALATE is made in %v, the table was written for %v", got, want)
	}
}

// What a masked target may be: the kind and the last four, and nothing at all of an identifier so short that four characters would be the whole of it.
func TestAMaskedTargetNeverShowsAWholeIdentifier(t *testing.T) {
	for ref, want := range map[string]string{mTarget: mMasked, "syn.item:A-1-2-3-4": "syn.item:****1234", "syn.item:12345": "syn.item:****2345", "syn.item:8213": "", "syn.item:8-2-1-3": "", "syn.item:": "", "syn.item:----": "",
		"TX88213": "", "two words:TX88213": "", "Syn.item:TX88213": ""} {
		m := newMatterRig(t)
		m.ev.intent.TargetRef = ref
		m.f.pol = decided(policy.Escalate, "syn.reason.synthetic")
		if got := m.matter("syn.reason.synthetic"); got.TargetMasked != want || !got.TargetConfirmed {
			t.Errorf("%q: %+v, want %q", ref, got, want)
		}
	}
}

// An intent that names no target has none to confirm.
func TestNoTargetIsNeverAConfirmedOne(t *testing.T) {
	m := newMatterRig(t)
	m.ev.intent.TargetRef = ""
	m.f.pol = decided(policy.Escalate, "syn.reason.synthetic")
	if got := m.matter("syn.reason.synthetic"); got != (HandoffMatter{Unresolved: mRequested}) {
		t.Errorf("%+v", got)
	}
}

// What could not be served is a code of the pack or nothing; a person's words never reach the console here.
func TestWhatCouldNotBeServedIsACodeOrNothing(t *testing.T) {
	for _, c := range []struct{ requested, node, want string }{{mRequested, "syn.node.one", mRequested}, {"", "syn.node.one", "syn.node.one"}, {"", "please call me", ""}, {"please call me", "syn.node.one", ""}} {
		m := newMatterRig(t)
		m.ev.intent.RequestedCapability, m.ev.intent.IntentNode = c.requested, c.node
		m.ev.req.EvidenceUnavailable = true
		if got := m.matter("INSUFFICIENT_EVIDENCE"); got != (HandoffMatter{Unresolved: c.want}) {
			t.Errorf("%+v: %+v, want %q alone", c, got, c.want)
		}
	}
}
