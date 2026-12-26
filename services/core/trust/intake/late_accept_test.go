package intake

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// US-18 (REQ-TRU-009, REQ-RES-004; INV-20, INV-25; A897, A1965): a confirmed compensation freezes the target, so no write goes on. When a person has already accepted that write for other evidence, the
// end is the refusal the acceptance is owed, a REJECT that names the old request, and not a handoff. All data is SYNTHETIC.

// lateAccepts is a Confirmations port that also knows a late ACCEPT.
type lateAccepts struct {
	*f13
	answer Confirmation
	late   bool
	err    error
	asked  []string
}

func (l *lateAccepts) LateAccept(_ context.Context, _ AdmittedIntent, evidence string) (Confirmation, bool, error) {
	l.asked = append(l.asked, evidence)
	return l.answer, l.late, l.err
}

func lateAcceptAt(t *testing.T, class reconcile.Classification, answer policy.Effect, l *lateAccepts) *evaluation {
	t.Helper()
	l.f13 = newFake13()
	l.f13.rec = RecordResult{DecisionID: "dec_synth0007"}
	ev := policyEval13(t, l.f13, &capPolicy{by: map[string]PolicyEvaluation{capCase: verdict("root", answer), capRoute: verdict("graph", policy.Permit)}})
	reads := &fake{rec: Reconciliation{Classification: class, Frozen: class == reconcile.ContradictoryState}}
	ev.svc.Ports.Confirmations, ev.svc.Ports.Reconciler, ev.svc.Ports.Clocks, ev.snapshotID = l, reads, reads, tSnapshot
	return ev
}

// runLate runs T10 to T15 as the real steps.
func runLate(t *testing.T, ev *evaluation) (decide.Decision, []decide.TraceEntry) {
	t.Helper()
	steps := decide.Steps{9: ev.t10, 10: ev.t11, 11: ev.t12, 12: ev.t13, 13: ev.t14, 14: ev.t15}
	for i := range 9 {
		steps[i] = func(context.Context) decide.StepResult { return decide.Continue() }
	}
	return decide.EvaluateBound(tctx(t), ev.version, steps, ev.bb)
}

var refusedOld = Confirmation{Status: ConfirmationRefused, RequestID: "cfr_synth0001"}

// The policy is asked, so the refusal rests on a complete basis; a policy that rejects as well does not hide the request, and its own layer says so.
func TestALateAcceptOverAConfirmedCompensationIsRefusedByName(t *testing.T) {
	for answer, layer := range map[policy.Effect]decide.LayerResult{policy.Permit: decide.Pass, policy.Reject: decide.Fail} {
		l := &lateAccepts{answer: refusedOld, late: true}
		ev := lateAcceptAt(t, reconcile.CompensationConfirmed, answer, l)
		d, trace := runLate(t, ev)
		stopped(t, string(answer), d, trace, decide.T13Confirmation, decide.Reject, []string{"NOT_AUTHORIZED"}, layers(layer))
		if len(l.recReqs) != 1 || l.recReqs[0].RefusedRequestID != "cfr_synth0001" || l.recReqs[0].RefusalReason != "" || len(l.recReqs[0].Steps) != 0 || !l.recReqs[0].Decision.HasCompleteBasis() {
			t.Fatalf("%s: recorded %+v, want one refusal that names the old request, on a complete basis, with no step", answer, l.recReqs)
		}
		if ev.late.recorded.DecisionID != "dec_synth0007" || len(l.asked) != 1 || l.asked[0] != tSetHash || l.called("Planner.Plan")+l.called("Confirmations.Status") != 0 {
			t.Errorf("%s: decision %q, asked with %v, calls %v; want the recorded decision, asked once with the evidence T9 kept, and nothing planned", answer, ev.late.recorded.DecisionID, l.asked, l.calls)
		}
	}
}

// A policy that sends the matter to a person still does.
func TestThePolicysOwnEscalationStandsOverALateAccept(t *testing.T) {
	l := &lateAccepts{answer: refusedOld, late: true}
	d, trace := runLate(t, lateAcceptAt(t, reconcile.CompensationConfirmed, policy.Escalate, l))
	stopped(t, "the policy escalates", d, trace, decide.T11Policy, decide.Escalate, []string{verdict("root", policy.Escalate).ReasonCode}, layers(decide.Fail))
}

// Every other frozen target ends as before: a handoff, recorded by the caller.
func TestAFrozenTargetWithNoLateAcceptStillGoesToAPerson(t *testing.T) {
	for name, c := range map[string]struct {
		class reconcile.Classification
		late  *lateAccepts
		asked int
	}{
		"nobody accepted":                        {reconcile.CompensationConfirmed, &lateAccepts{}, 1},
		"a contradiction, whatever was accepted": {reconcile.ContradictoryState, &lateAccepts{answer: refusedOld, late: true}, 0},
	} {
		d, trace := runLate(t, lateAcceptAt(t, c.class, policy.Permit, c.late))
		stopped(t, name, d, trace, decide.T10Reconciliation, decide.Escalate, []string{"TARGET_FROZEN"}, escalateAtT10)
		if len(c.late.recReqs) != 0 || len(c.late.asked) != c.asked {
			t.Errorf("%s: %d records, asked %d times; want none and %d", name, len(c.late.recReqs), len(c.late.asked), c.asked)
		}
	}
}

func TestALateAcceptThatIsNotARefusalOrCannotBeReadFailsClosed(t *testing.T) {
	for name, l := range map[string]*lateAccepts{
		"the store cannot be read":     {err: errors.New("synthetic")},
		"not a refusal":                {answer: given13(), late: true},
		"a refusal for another reason": {answer: Confirmation{Status: ConfirmationRefused, RequestID: "cfr_synth0001", RefusalReason: "APPROVER_NOT_ELIGIBLE"}, late: true},
		"no request named":             {answer: Confirmation{Status: ConfirmationRefused}, late: true},
	} {
		d, trace := runLate(t, lateAcceptAt(t, reconcile.CompensationConfirmed, policy.Permit, l))
		failedClosed(t, name, d, trace, decide.T10Reconciliation)
		if len(l.recReqs) != 0 {
			t.Errorf("%s: %d decisions recorded, want none", name, len(l.recReqs))
		}
	}
}
