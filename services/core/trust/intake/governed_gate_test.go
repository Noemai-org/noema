package intake

// GW1 (A1320; REQ-TRU-014, INV-32, INV-31, INV-20, INV-03; SYNTHETIC): the end of T11 asks the governed-write gate for the plan's one write step. ELIGIBLE goes on with the reservation T15 makes in the
// decision's own transaction; REJECT and ESCALATE end the evaluation with the pack reason code the port gives; a capability the port does not govern is untouched; an answer the gate does not know
// fails closed. The gate holds no number and no pack word: it carries what the port says.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

const (
	gCap      = "x.cap.reverse_thing"
	gTarget   = "txn_synth0001"
	gReason   = "x.reason.already_corrected"
	gPlanHash = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
	gParams   = "sha256:0000000000000000000000000000000000000000000000000000000000000002"
)

type governedFake struct {
	ans   GovernedAnswer
	err   error
	asked []GovernedQuery
}

func (g *governedFake) Evaluate(_ context.Context, q GovernedQuery) (GovernedAnswer, error) {
	g.asked = append(g.asked, q)
	return g.ans, g.err
}

type permitCaps struct{ *fake }

func (permitCaps) Check(context.Context, string, string, string) (Capability, error) {
	return Capability{ID: gCap, Registered: true, RoleAllowed: true}, nil
}

type onePlan struct{}

func (onePlan) Plan(context.Context, PlanRequest) (Plan, error) {
	return Plan{Hash: gPlanHash, Steps: []PlanStep{{CapabilityID: gCap, TargetRef: gTarget, ParamsHash: gParams, Magnitude: &PlanMagnitude{Value: 250000, Unit: "UNIT"}}}}, nil
}

// governedEv is a write evaluation with the policy permitting, the plan of one governed step and the gate wired.
func governedEv(t *testing.T, g Governed) (*evaluation, *fake) {
	t.Helper()
	f := &fake{pol: decided(policy.Permit, ""), authorized: []string{gCap}}
	ev := newEv(t, f)
	ev.late.needsWrite = true
	ev.svc.Governed = g
	ev.svc.Ports.Planner = onePlan{}
	ev.svc.Ports.Capabilities = permitCaps{f}
	ev.intent.TargetRef = gTarget
	ev.classification = "REJECTED_CONFIRMED"
	ev.firstRead = true
	ev.first = []string{gCap}
	return ev, f
}

func TestAnEligibleGovernedStepGoesOnAndCarriesItsReservation(t *testing.T) {
	g := &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible, Unit: "UNIT", Reserve: 250000}}
	ev, _ := governedEv(t, g)
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "eligible", trace, decide.T11Policy)
	if ev.late.reservation == nil || ev.late.reservation.Unit != "UNIT" || ev.late.reservation.Magnitude != 250000 || ev.late.reservationStep != 0 {
		t.Fatalf("reservation %+v, want 250000 UNIT at step 0", ev.late.reservation)
	}
	if len(g.asked) != 1 || g.asked[0].CapabilityID != gCap || g.asked[0].Classification != "REJECTED_CONFIRMED" || g.asked[0].Step.Magnitude == nil || g.asked[0].Step.Magnitude.Value != 250000 {
		t.Fatalf("asked %+v: one question, about the step's capability, classification and magnitude", g.asked)
	}
}

func TestARejectedGovernedStepEndsT11InRejectWithThePacksReasonAndReservesNothing(t *testing.T) {
	g := &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Reject, ReasonCode: gReason}}
	ev, _ := governedEv(t, g)
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "reject", d, trace, decide.T11Policy, decide.Reject, []string{gReason}, rejectLayers)
	if ev.late.reservation != nil {
		t.Fatalf("a refusal reserved %+v", ev.late.reservation)
	}
}

func TestAnEscalatedOrWaitingGovernedStepEndsT11InEscalateWithThePacksReason(t *testing.T) {
	for _, disp := range []finality.Disposition{finality.Escalate, finality.Wait} {
		g := &governedFake{ans: GovernedAnswer{Governed: true, Disposition: disp, ReasonCode: "x.reason.finality_not_established"}}
		ev, _ := governedEv(t, g)
		d, trace := run(t, ev, decide.T11Policy)
		stopped(t, string(disp), d, trace, decide.T11Policy, decide.Escalate, []string{"x.reason.finality_not_established"}, rejectLayers)
	}
}

func TestAnUngovernedStepIsNotTouchedAndAnUnknownAnswerFailsClosed(t *testing.T) {
	ev, _ := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: false, Disposition: finality.Reject, ReasonCode: gReason}})
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "not governed", trace, decide.T11Policy)
	for name, g := range map[string]*governedFake{
		"unknown disposition":  {ans: GovernedAnswer{Governed: true, Disposition: "MAYBE"}},
		"eligible with a code": {ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible, ReasonCode: gReason}},
		"reject with no code":  {ans: GovernedAnswer{Governed: true, Disposition: finality.Reject}},
		"reserve with no unit": {ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible, Reserve: 5}},
		"a failing port":       {err: errFault},
	} {
		ev, _ := governedEv(t, g)
		d, _ := run(t, ev, decide.T11Policy)
		if d.Outcome() != decide.Unknown {
			t.Errorf("%s: outcome %s, want UNKNOWN (fail closed)", name, d.Outcome())
		}
	}
}
