package intake

// A2285 (REQ-TRU-017, REQ-TRU-002, REQ-AUD-001; INV-03, INV-25; SoT v1.18 §39 "Fail closed"; EC-E16; SYNTHETIC): a write whose capability has no mode setting is refused at the end of T11, the last step that may
// refuse (PERD 23.3), with one closed core code, and the refusal is recorded. Before, the Recorder's gate refused the grant at T15, nothing was recorded, and only a log line said why.

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// modesFake holds the capabilities that have a setting. It records what it was asked.
type modesFake struct {
	set   map[string]bool
	err   error
	asked [][2]string
}

func (m *modesFake) HasMode(_ context.Context, tenantID, capabilityID string) (bool, error) {
	m.asked = append(m.asked, [2]string{tenantID, capabilityID})
	return m.set[capabilityID], m.err
}

// A2410 (ruling 14 of 31 Dec 2026), a deliberate change of the A2285 tests in this file: a capability nobody enabled is no longer a REJECT with CAPABILITY_MODE_NOT_SET but an ESCALATE (a HANDOFF, A2043)
// with CAPABILITY_NOT_ENABLED, read from the tenant's own capability-mode record. The questions asked, the step (T11), the three layers of authority and the record-first rule are what they were; only
// the outcome and the reason changed, in each assertion below. The old code stays in the closed list for the records already written.
func TestA2285AWriteWithNoModeSettingIsRefusedAtT11WithTheClosedReason(t *testing.T) {
	m := &modesFake{}
	ev, _ := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible}})
	ev.svc.Modes = m
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "no setting", d, trace, decide.T11Policy, decide.Escalate, []string{decide.ReasonCapabilityNotEnabled}, passed())
	if want := [][2]string{{ev.req.Session.TenantID, gCap}}; !reflect.DeepEqual(m.asked, want) {
		t.Errorf("asked %v, want %v: the session's tenant and the plan's capability", m.asked, want)
	}
}

func TestA2285AWriteWithAModeSettingGoesOn(t *testing.T) {
	ev, _ := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible}})
	ev.svc.Modes = &modesFake{set: map[string]bool{gCap: true}}
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "a setting", trace, decide.T11Policy)
}

// A setting that cannot be read is neither: the step fails closed, and the Record is not told that the enterprise set nothing.
func TestA2285ASettingThatCannotBeReadFailsClosedAndIsNotCalledUnset(t *testing.T) {
	for name, set := range map[string]map[string]bool{"unset": nil, "set": {gCap: true}} {
		ev, _ := governedEv(t, &governedFake{ans: GovernedAnswer{}})
		ev.svc.Modes = &modesFake{set: set, err: errFault}
		d, trace := run(t, ev, decide.T11Policy)
		failedClosed(t, name, d, trace, decide.T11Policy)
	}
}

// The refusal comes only where the evaluation would have gone on: a policy that refuses, and a finality answer that refuses or hands off, keep their own reason, and the setting is not asked about.
func TestA2285TheStepsOwnRefusalComesFirst(t *testing.T) {
	m := &modesFake{}
	ev, _ := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Reject, ReasonCode: gReason}})
	ev.svc.Modes = m
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "finality", d, trace, decide.T11Policy, decide.Reject, []string{gReason}, rejectLayers)

	ev, _ = governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Escalate, ReasonCode: gReason}})
	ev.svc.Modes = m
	d, trace = run(t, ev, decide.T11Policy)
	stopped(t, "handoff", d, trace, decide.T11Policy, decide.Escalate, []string{gReason}, rejectLayers)

	ev, f := governedEv(t, nil)
	f.pol = decided(policy.Reject, gReason)
	ev.svc.Governed, ev.svc.Modes = nil, m
	d, trace = run(t, ev, decide.T11Policy)
	stopped(t, "policy", d, trace, decide.T11Policy, decide.Reject, []string{gReason}, rejectLayers)
	if len(m.asked) != 0 {
		t.Errorf("asked %v after the step had its own answer", m.asked)
	}
}

type noModePlan struct{}

func (noModePlan) Plan(context.Context, PlanRequest) (Plan, error) { return Plan{}, errFault }

// A read writes nothing, so it has no mode to ask about here (READ needs no Trust decision, SoT §39): not even its plan is asked for, so a planner that fails cannot stop it. A service with no port asks nothing.
func TestA2285AReadAndAServiceWithNoPortAskNothing(t *testing.T) {
	m := &modesFake{}
	ev, _ := governedEv(t, nil)
	ev.svc.Governed, ev.svc.Modes, ev.late.needsWrite = nil, m, false
	ev.svc.Ports.Planner = noModePlan{}
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "a read", trace, decide.T11Policy)
	if len(m.asked) != 0 {
		t.Errorf("a read asked %v", m.asked)
	}
	ev, _ = governedEv(t, nil)
	ev.svc.Governed = nil
	_, trace = run(t, ev, decide.T11Policy)
	wentOn(t, "no port", trace, decide.T11Policy)
}

type twoStepPlan struct{ caps []string }

func (p twoStepPlan) Plan(context.Context, PlanRequest) (Plan, error) {
	out := Plan{Hash: gPlanHash}
	for _, c := range p.caps {
		out.Steps = append(out.Steps, PlanStep{CapabilityID: c, TargetRef: gTarget, ParamsHash: gParams})
	}
	return out, nil
}

// Every step of the plan is asked about, so a plan is refused when any of its capabilities was never enabled, whatever the order.
func TestA2285EveryStepOfThePlanNeedsAModeSetting(t *testing.T) {
	const other = "x.cap.other_thing"
	for _, order := range [][]string{{gCap, other}, {other, gCap}} {
		ev, f := governedEv(t, nil)
		f.authorized = []string{gCap, other}
		ev.first = []string{gCap, other}
		ev.svc.Governed, ev.svc.Ports.Planner = nil, twoStepPlan{order}
		ev.svc.Modes = &modesFake{set: map[string]bool{gCap: true}}
		d, trace := run(t, ev, decide.T11Policy)
		stopped(t, order[0]+" first", d, trace, decide.T11Policy, decide.Escalate, []string{decide.ReasonCapabilityNotEnabled}, passed())
	}
}

// The refusal is on the Record before it is returned (EC-E16, INV-25): the decision with its complete basis and its reason, no step, no plan, no turn and no grant. A Record that fails leaves UNKNOWN.
func TestA2285TheRefusalIsRecordedBeforeItIsReturned(t *testing.T) {
	evaluate := func(recErr error) (Result, *f13) {
		f := newFake13()
		f.rec, f.recErr = RecordResult{DecisionID: "dec_synth0011"}, recErr
		f.authorized = []string{capCase}
		ev := newEval13(t, f)
		ev.svc.Modes = &modesFake{}
		ev.req.TurnID = turnSynth
		steps := ev.lateSteps()
		steps[decide.T11Policy-1] = func(ctx context.Context) decide.StepResult {
			r, err := ev.resolved()
			if err != nil {
				return decide.FailStep(err)
			}
			d, stop, err := ev.modeGate(ctx, r)
			switch {
			case err != nil:
				return decide.FailStep(err)
			case stop:
				return decide.Stop(d)
			}
			return decide.Continue()
		}
		return ev.run(tctx(t), steps), f
	}
	res, f := evaluate(nil)
	if res.Decision.Outcome() != decide.Escalate || res.DecisionID != "dec_synth0011" || len(res.GrantIDs) != 0 {
		t.Fatalf("%s %v ID %q grants %v, want a recorded ESCALATE with no grant", res.Decision.Outcome(), codes13(res.Decision), res.DecisionID, res.GrantIDs)
	}
	if len(f.recReqs) != 1 {
		t.Fatalf("Record called %d times, want once", len(f.recReqs))
	}
	r := f.recReqs[0]
	if got := codes13(r.Decision); !reflect.DeepEqual(got, []string{decide.ReasonCapabilityNotEnabled}) || !r.Decision.HasCompleteBasis() || r.TurnID != "" || len(r.Steps) != 0 || r.PlanHash != "" {
		t.Errorf("recorded %v, complete basis %v, turn %q, %d steps, plan %q", got, r.Decision.HasCompleteBasis(), r.TurnID, len(r.Steps), r.PlanHash)
	}
	if res, _ := evaluate(errFault); res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
		t.Errorf("the Record failed and the answer is %s with ID %q, want UNKNOWN with none", res.Decision.Outcome(), res.DecisionID)
	}
}

// SR2 on noema#1895, A2320, A225, A2121 (REQ-TRU-017, REQ-TRU-006; INV-03; SYNTHETIC): a matter whose clock has run out is handed to a person even when the capability has no mode setting. The refusal for a missing
// setting comes only where T12 would have let the evaluation go on; an ESCALATE has no steps, so the Recorder's mode gate never refused it, and a REJECT here would raise nothing and leave nobody told.
func TestA2320ABreachedClockIsHandedOverEvenWhenTheCapabilityHasNoModeSetting(t *testing.T) {
	m := &modesFake{}
	ev, f := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible}})
	ev.svc.Modes = m
	f.set = ClockSet{AtRisk: quarterOf, Clocks: []ClockInstance{clockAt("x.clock.breached", 0)}}
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "a breached clock and no setting", trace, decide.T11Policy)
	if len(m.asked) != 0 {
		t.Errorf("the setting was asked about %v although T12 ends the evaluation", m.asked)
	}
	d, trace := run(t, ev, decide.T12Clocks)
	stopped(t, "a breached clock and no setting", d, trace, decide.T12Clocks, decide.Escalate, []string{"CLOCK_BREACHED_UNROUTED"}, escalateAtT12)
}

// The same holds for a spent dispatch budget (A224, A2320): the ESCALATE at T12 is not pre-empted by the missing setting.
func TestA2320ASpentDispatchBudgetIsHandedOverEvenWhenTheCapabilityHasNoModeSetting(t *testing.T) {
	m := &modesFake{}
	ev, f := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible}})
	ev.svc.Modes = m
	f.dispatch = DispatchCount{Used: 1, Limit: 1}
	ev.intent.CorrelationID = "corr_synth0001"
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "a spent budget and no setting", trace, decide.T11Policy)
	d, trace := run(t, ev, decide.T12Clocks)
	stopped(t, "a spent budget and no setting", d, trace, decide.T12Clocks, decide.Escalate, []string{"DISPATCH_BUDGET_EXHAUSTED"}, escalateAtT12)
}
