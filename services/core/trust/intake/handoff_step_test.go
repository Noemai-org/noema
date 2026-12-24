package intake

// EXE-18 (REQ-TRU-010; INV-03, INV-06, INV-16, INV-20, INV-25; A1853, A1865): the declared handoff step of a recorded ESCALATE passes what stops every other write (stale evidence, a freeze, an
// unsettled target, a breached clock), and nothing else passes. Every value is SYNTHETIC.

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const tHandoffCap = "syn.cap.deliver_handoff"

// handOff makes an evaluation the declared handoff step of the recorded ESCALATE.
func handOff(ev *evaluation, disp *dispFake) *evaluation {
	ev.svc.HandoffSteps = planSet{tHandoffCap: true}
	if disp != nil {
		ev.svc.Dispositions = disp
	}
	ev.intent.CorrelationID = tCorr
	ev.step = &stepScope{capabilityID: tHandoffCap, disposition: tDisp}
	return ev
}

func dispositionOf(intentID string) *dispFake {
	return &dispFake{found: true, d: RecordedDisposition{Outcome: "ESCALATE", IntentID: intentID, CorrelationID: tCorr, ReasonCodes: []string{"TARGET_FROZEN", "OTHER"}, SnapshotID: "evs_synth0900"}}
}

// notTheHandoff are the continuations that are not the declared handoff step of this intent's ESCALATE. Each keeps every stop.
func notTheHandoff(intentID string) map[string]func(ev *evaluation) {
	disp := func(mut func(*dispFake)) func(*evaluation) {
		return func(ev *evaluation) { d := dispositionOf(intentID); mut(d); handOff(ev, d) }
	}
	return map[string]func(ev *evaluation){
		"a first evaluation": func(ev *evaluation) { handOff(ev, dispositionOf(intentID)); ev.step = nil },
		"another capability": func(ev *evaluation) { handOff(ev, dispositionOf(intentID)); ev.step.capabilityID = tWriteCap },
		"a step of the escalation plan only": func(ev *evaluation) {
			handOff(ev, dispositionOf(intentID))
			ev.svc.HandoffSteps, ev.svc.Escalation = nil, planSet{tHandoffCap: true}
		},
		"no decision named":    func(ev *evaluation) { handOff(ev, dispositionOf(intentID)); ev.step.disposition = "" },
		"no Record":            func(ev *evaluation) { handOff(ev, nil); ev.svc.Dispositions = nil },
		"not on the Record":    disp(func(d *dispFake) { d.found = false }),
		"another intent":       disp(func(d *dispFake) { d.d.IntentID = "int_synth0777" }),
		"another conversation": disp(func(d *dispFake) { d.d.CorrelationID = "corr_synth77" }),
		"not an ESCALATE":      disp(func(d *dispFake) { d.d.Outcome = "ALLOW" }),
	}
}

func staleEvidence(f *f7) {
	f.evid.Items = []SourceItem{item("evi_synth0001", "syn.src.first", 90, 60, contracts.EnumsV1FactStatusSTALE), item("evi_synth0002", "syn.src.second", 5, 60, contracts.EnumsV1FactStatusUNAVAILABLE)}
}

func TestAHandoffRecordsStaleAndMissingEvidenceAsItIsAndGoesOn(t *testing.T) {
	f := newFake()
	staleEvidence(f)
	ev := handOff(newEval(t, resolvedView(), f, nil), dispositionOf("int_synth0001"))
	d, trace := runStep(t, ev, decide.T9Evidence)
	continued(t, "a handoff", d, trace, decide.T9Evidence)
	b, err := ev.bb.Basis()
	if err != nil || b.EvidenceSnapshotID != t7Snapshot || len(b.EvidenceFreshness) != 2 || b.EvidenceFreshness[0].AgeSeconds != 90 {
		t.Errorf("recorded %+v (%v), want both items with their true ages", b, err)
	}
	for name, mut := range notTheHandoff("int_synth0001") {
		f := newFake()
		staleEvidence(f)
		ev := newEval(t, resolvedView(), f, nil)
		mut(ev)
		if d, _ := runStep(t, ev, decide.T9Evidence); d.Outcome() != decide.Escalate {
			t.Errorf("%s: %s, want ESCALATE on stale evidence", name, d.Outcome())
		}
	}
}

// The handoff keeps every other rule of T9: a snapshot, and one that is this intent's.
func TestAHandoffStillNeedsItsOwnSnapshot(t *testing.T) {
	for name, tweak := range map[string]setup{
		"no snapshot":              func(e *evaluation, _ *f7) { e.req.EvidenceSnapshotID = "" },
		"another intent's":         func(_ *evaluation, f *f7) { f.evid.IntentID = "int_synth0777" },
		"an unknown fact status":   func(_ *evaluation, f *f7) { f.evid.Items[0].Status = "SOMETHING" },
		"a Record that cannot say": func(e *evaluation, _ *f7) { e.svc.Dispositions.(*dispFake).err = errors.New("injected") },
	} {
		f := newFake()
		ev := handOff(newEval(t, resolvedView(), f, nil), dispositionOf("int_synth0001"))
		tweak(ev, f)
		if d, _ := runStep(t, ev, decide.T9Evidence); d.Outcome() != decide.Unknown {
			t.Errorf("%s: %s, want UNKNOWN", name, d.Outcome())
		}
	}
}

func TestAHandoffPassesT10WhateverTheTargetsStateAndNothingElseDoes(t *testing.T) {
	stops := map[string]Reconciliation{
		"a contradiction freeze":  {Classification: reconcile.ContradictoryState, Frozen: true, EscalateReason: tPackCode},
		"a freeze with no reason": {Classification: reconcile.ContradictoryState, Frozen: true},
		"an unknown outcome":      {Classification: reconcile.ExecutionOutcomeUnknown, EscalateReason: tPackCode + "_other"},
		"an unmapped state":       {Classification: reconcile.PossibleDuplicate},
		"an open window":          {Classification: reconcile.InsufficientEvidence, WaitUntil: tNow + 60},
	}
	for name, rec := range stops {
		ev := handOff(newEv(t, &fake{rec: rec}), dispositionOf(tIntentID))
		_, trace := run(t, ev, decide.T10Reconciliation)
		wentOn(t, name, trace, decide.T10Reconciliation)
		if ev.waitUntil != 0 || ev.classification != rec.Classification || ev.frozen != rec.Frozen {
			t.Errorf("%s: wait %d, classification %q, frozen %v; want what T10 found, and no wait", name, ev.waitUntil, ev.classification, ev.frozen)
		}
		for who, mut := range notTheHandoff(tIntentID) {
			ev := newEv(t, &fake{rec: rec}).withCapability(tWriteCap)
			mut(ev)
			_, trace := run(t, ev, decide.T10Reconciliation)
			passed := trace[len(trace)-1].Step == decide.T11Policy
			if passed && ev.waitUntil == 0 {
				t.Errorf("%s, %s: passed T10", name, who)
			}
		}
	}
	for name, rec := range map[string]Reconciliation{
		"no classification":        {},
		"a window that has closed": {Classification: reconcile.InsufficientEvidence, WaitUntil: tNow},
		"a frozen window":          {Classification: reconcile.InsufficientEvidence, WaitUntil: tNow + 60, Frozen: true},
	} {
		d, trace := run(t, handOff(newEv(t, &fake{rec: rec}), dispositionOf(tIntentID)), decide.T10Reconciliation)
		failedClosed(t, name, d, trace, decide.T10Reconciliation)
	}
}

func TestAHandoffIsNotStoppedByAClockAndItsBudgetHolds(t *testing.T) {
	breached := ClockSet{AtRisk: quarterOf, Clocks: []ClockInstance{clockAt("syn.clock.breached", 0)}}
	for name, routing := range map[string]ClockRouting{"routed": {Escalate: true, ReasonCode: tPackCode}, "unrouted": {}} {
		f := &fake{set: breached, routing: routing, authorized: []string{tHandoffCap}, dispatch: DispatchCount{Limit: 1}}
		ev := handOff(newEv(t, f), dispositionOf(tIntentID))
		ev.step.runnable, ev.late.needsWrite, ev.intent.TargetRef = runnableOf{tHandoffCap}, true, tTarget
		_, trace := run(t, ev, decide.T12Clocks)
		wentOn(t, name, trace, decide.T12Clocks)
		if ev.slaPhase != string(clocks.Breached) || len(f.gotDispatch) != 1 || f.gotDispatch[0].CapabilityID != tHandoffCap {
			t.Errorf("%s: phase %q, budget asked %+v; want BREACHED and the budget of the handoff alone", name, ev.slaPhase, f.gotDispatch)
		}
		f = &fake{set: breached, routing: routing, authorized: []string{tHandoffCap}, dispatch: DispatchCount{Used: 1, Limit: 1}}
		ev = handOff(newEv(t, f), dispositionOf(tIntentID))
		ev.step.runnable, ev.late.needsWrite, ev.intent.TargetRef = runnableOf{tHandoffCap}, true, tTarget
		if d, _ := run(t, ev, decide.T12Clocks); d.Outcome() != decide.Escalate || !slices.Equal(reasonList(d), []string{"DISPATCH_BUDGET_EXHAUSTED"}) {
			t.Errorf("%s with the budget spent: %s %v", name, d.Outcome(), reasonList(d))
		}
		for who, mut := range notTheHandoff(tIntentID) {
			ev := newEv(t, &fake{set: breached, routing: routing, dispatch: DispatchCount{Limit: 1}})
			mut(ev)
			if d, _ := run(t, ev, decide.T12Clocks); d.Outcome() != decide.Escalate {
				t.Errorf("%s, %s: %s, want ESCALATE on a breached clock", name, who, d.Outcome())
			}
		}
	}
}

// The start of a clock is in the evidence, and missing evidence is the usual reason of a handoff: the clock that cannot be read stops every other step and not the handoff.
func TestAHandoffNeedsNoClockItCannotRead(t *testing.T) {
	unread := map[string]bool{"Applicable": true}
	f := &fake{fail: unread, authorized: []string{tHandoffCap}, dispatch: DispatchCount{Limit: 1}}
	ev := handOff(newEv(t, f), dispositionOf(tIntentID))
	ev.step.runnable, ev.late.needsWrite, ev.intent.TargetRef = runnableOf{tHandoffCap}, true, tTarget
	_, trace := run(t, ev, decide.T12Clocks)
	wentOn(t, "the handoff", trace, decide.T12Clocks)
	if ev.slaPhase != "" || len(f.gotDispatch) != 1 {
		t.Errorf("phase %q, budget asked %d times; want no phase and the budget asked once", ev.slaPhase, len(f.gotDispatch))
	}
	f = &fake{fail: unread, authorized: []string{tHandoffCap}, dispatch: DispatchCount{Used: 1, Limit: 1}}
	ev = handOff(newEv(t, f), dispositionOf(tIntentID))
	ev.step.runnable, ev.late.needsWrite, ev.intent.TargetRef = runnableOf{tHandoffCap}, true, tTarget
	if d, _ := run(t, ev, decide.T12Clocks); !slices.Equal(reasonList(d), []string{"DISPATCH_BUDGET_EXHAUSTED"}) {
		t.Errorf("with the budget spent: %s %v", d.Outcome(), reasonList(d))
	}
	for who, mut := range notTheHandoff(tIntentID) {
		ev := newEv(t, &fake{fail: unread, dispatch: DispatchCount{Limit: 1}})
		mut(ev)
		if d, _ := run(t, ev, decide.T12Clocks); d.Outcome() != decide.Unknown {
			t.Errorf("%s: %s, want UNKNOWN", who, d.Outcome())
		}
	}
}

// handoffEval13 is the handoff step at T13 to T15 on a frozen target, with facts a caller tried to give.
func handoffEval13(t *testing.T) (*evaluation, *f13, *capPolicy) {
	t.Helper()
	f := newFake13()
	f.caps[tHandoffCap] = Capability{ID: tHandoffCap, Registered: true, RoleAllowed: true}
	f.plan = writePlan(stepOn(tHandoffCap, tTarget))
	f.rec = RecordResult{DecisionID: "dec_synth0002", GrantIDs: []string{"grt_synth0002"}}
	p := &capPolicy{by: map[string]PolicyEvaluation{tHandoffCap: verdict("root", policy.Permit)}}
	ev := handOff(policyEval13(t, f, p), dispositionOf(tIntent))
	ev.step.runnable = runnableOf{tHandoffCap}
	ev.step.facts = map[string]string{HandoffReasonFact: "caller_reason", HandoffTargetFact: "syn.account:1234567890", "handoff_refund": "x"}
	ev.intent.TargetRef, ev.intent.RequestedCapability = tTarget, "syn.cap.asked_for"
	ev.capability = &Capability{ID: tHandoffCap, Registered: true, RoleAllowed: true} // as T4 leaves it
	ev.frozen = true
	return ev, f, p
}

func TestAHandoffOnAFrozenTargetIsAllowedWithTheRecordsFactsOnly(t *testing.T) {
	ev, f, p := handoffEval13(t)
	res := ev.run(tctx(t), ev.policySteps())
	if res.Decision.Outcome() != decide.Allow {
		t.Fatalf("%s %v, want ALLOW of the handoff", res.Decision.Outcome(), res.Trace)
	}
	if !slices.Equal(p.queried(), []string{tHandoffCap}) {
		t.Errorf("the policy was asked about %v, want the handoff alone", p.queried())
	}
	r := rec0(t, f)
	if r.DispositionDecisionID != tDisp || len(r.Steps) != 1 || r.Steps[0].CapabilityID != tHandoffCap {
		t.Errorf("recorded %+v, want one step that names its ESCALATE", r)
	}
	want := map[string]string{HandoffRefFact: "hof_synth0900", HandoffDecisionFact: tDisp, HandoffReasonFact: "TARGET_FROZEN", HandoffUnresolvedFact: "syn.cap.asked_for",
		HandoffEvidenceFact: "evs_synth0900"}
	got := f.planReq[len(f.planReq)-1].Facts
	for k, v := range want {
		if got[k] != v || r.PlanInputs.Facts[k] != v {
			t.Errorf("fact %s: planned %q, stored %q, want %q", k, got[k], r.PlanInputs.Facts[k], v)
		}
	}
	if v, ok := got[HandoffTargetFact]; ok { // tTarget has no kind, so there is no target the contract can carry
		t.Errorf("an unmaskable target was planned: %q", v)
	}
}

func TestAFrozenTargetStillRefusesEverythingThatIsNotTheHandoff(t *testing.T) {
	for name, mut := range notTheHandoff(tIntent) {
		ev, f, _ := handoffEval13(t)
		mut(ev)
		if ev.step != nil {
			ev.step.runnable = runnableOf{ev.step.capabilityID}
		}
		res := ev.run(tctx(t), ev.policySteps())
		if res.Decision.Outcome() == decide.Allow || len(res.GrantIDs) != 0 || f.called("Recorder.Record") != 0 && len(f.recReqs[0].Steps) != 0 {
			t.Errorf("%s: %s, grants %v; want no grant on a frozen target", name, res.Decision.Outcome(), res.GrantIDs)
		}
		for _, r := range f.planReq {
			for k := range r.Facts {
				if slices.Contains([]string{HandoffRefFact, HandoffDecisionFact, HandoffReasonFact, HandoffUnresolvedFact, HandoffEvidenceFact, HandoffTargetFact}, k) {
					t.Errorf("%s: the plan request carries %s", name, k)
				}
			}
		}
	}
}

// A handoff capability is planned only as the step that follows its own ESCALATE, also on a target that is not frozen and for an intent that asks for it by name.
func TestAHandoffCapabilityIsNeverPlannedWithoutItsDisposition(t *testing.T) {
	for name, mut := range notTheHandoff(tIntent) {
		if name == "another capability" || name == "a step of the escalation plan only" { // the step is not a declared handoff, so this rule says nothing about it
			continue
		}
		ev, _, _ := handoffEval13(t)
		mut(ev)
		ev.frozen, ev.intent.RequestedCapability = false, tHandoffCap
		if ev.step != nil {
			ev.step.runnable = runnableOf{tHandoffCap}
		}
		if res := ev.run(tctx(t), ev.policySteps()); res.Decision.Outcome() == decide.Allow {
			t.Errorf("%s: ALLOW for a handoff nobody decided", name)
		}
	}
}

func TestAHandoffsRefusalsAreUnchanged(t *testing.T) {
	for name, mut := range map[string]func(*evaluation, *f13, *capPolicy){
		"the policy rejects": func(_ *evaluation, _ *f13, p *capPolicy) { p.by[tHandoffCap] = PolicyEvaluation{Effect: policy.Reject} },
		"prohibited": func(_ *evaluation, f *f13, _ *capPolicy) {
			f.caps[tHandoffCap] = Capability{ID: tHandoffCap, Registered: true, RoleAllowed: true, Prohibited: true}
		},
		"not runnable":   func(ev *evaluation, _ *f13, _ *capPolicy) { ev.step.runnable = runnableOf{} },
		"another target": func(_ *evaluation, f *f13, _ *capPolicy) { f.plan = writePlan(stepOn(tHandoffCap, "txn_synth0999")) },
		"two steps": func(_ *evaluation, f *f13, _ *capPolicy) {
			f.plan = writePlan(stepOn(tHandoffCap, tTarget), stepOn(tHandoffCap, tTarget))
		},
	} {
		ev, f, p := handoffEval13(t)
		mut(ev, f, p)
		if res := ev.run(tctx(t), ev.policySteps()); res.Decision.Outcome() == decide.Allow {
			t.Errorf("%s: ALLOW", name)
		}
	}
}

func TestTheMaskedTargetShowsAKindAndAtMostFourCharacters(t *testing.T) {
	for in, want := range map[string]string{
		"syn.transaction:TX88213": "syn.transaction:****8213", "acct.contact:c_1": "acct.contact:****c1", "syn.account:0123456789": "syn.account:****6789",
		"syn.transaction:tx-88.1": "syn.transaction:****x881", "syn.transaction:": "", "syn.transaction:._-": "", "TX88213": "", "Bad Kind:TX88213": "", "syn:TX88213": "",
	} {
		if got, ok := maskedTarget(in); ok != (want != "") || ok && got != want {
			t.Errorf("%q: %q %v, want %q", in, got, ok, want)
		}
	}
}

// What cannot be said in the contract's form is left out, so the plan is refused; it is never said in another form.
func TestAHandoffFactThatIsNotInTheContractsFormIsLeftOut(t *testing.T) {
	ev, _, _ := handoffEval13(t)
	if d, err := ev.handoffStep(tctx(t)); err != nil || d == nil {
		t.Fatalf("%+v %v, want the recorded ESCALATE", d, err)
	}
	ev.verified.ReasonCodes, ev.verified.SnapshotID, ev.intent.RequestedCapability, ev.intent.IntentNode = []string{"two words"}, "a,b", "", "bad node"
	ev.step.disposition = "dec_"
	ev.intent.TargetRef = "nothing"
	if got := ev.withHandoffFacts(map[string]string{"kept": "v"}); !maps.Equal(got, map[string]string{"kept": "v"}) {
		t.Errorf("facts %v, want none of the handoff's", got)
	}
	ev.verified.SnapshotID = ""
	if got := ev.withHandoffFacts(map[string]string{}); got[HandoffEvidenceFact] != ev.req.EvidenceSnapshotID {
		t.Errorf("evidence %q, want the step's own snapshot when the decision read none", got[HandoffEvidenceFact])
	}
}
