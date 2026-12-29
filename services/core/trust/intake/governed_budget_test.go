package intake

// RCV-06, ruling A1436 (REQ-TRU-014, REQ-RCV-003; INV-07, INV-37; SYNTHETIC): the A1405 rule covers every ESCALATE of a governed write, whatever its cause. A spent dispatch budget on a write the
// governed gate answered for (T11) ends in a
// recorded ESCALATE with no grant, and so does the same budget on a write the gate does not govern.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
)

// budgetSpentAfterGate runs T11 as the governed gate with the given answer and T12 as the real dispatch budget, with the key's budget spent.
func budgetSpentAfterGate(t *testing.T, ans GovernedAnswer) (Result, *f13) {
	t.Helper()
	return t12AfterGate(t, ans, DispatchCount{Used: 2, Limit: 2})
}

// t12AfterGate is the same with the count the port answers for the key.
func t12AfterGate(t *testing.T, ans GovernedAnswer, count DispatchCount) (Result, *f13) {
	t.Helper()
	f := newFake13()
	f.rec = RecordResult{DecisionID: "dec_synth0008"}
	f.authorized = []string{capCase}
	f.dispatch = count
	ev := newEval13(t, f)
	ev.svc.Governed = &governedFake{ans: ans}
	ev.classification = "REJECTED_CONFIRMED"
	steps := ev.lateSteps()
	steps[decide.T11Policy-1] = func(ctx context.Context) decide.StepResult {
		r, err := ev.resolved()
		if err != nil {
			return decide.FailStep(err)
		}
		d, stop, err := ev.governedGate(ctx, r)
		if err != nil {
			return decide.FailStep(err)
		}
		if stop {
			return decide.Stop(d)
		}
		return decide.Continue()
	}
	steps[decide.T12Clocks-1] = func(ctx context.Context) decide.StepResult {
		r, err := ev.resolved()
		if err != nil {
			return decide.FailStep(err)
		}
		return ev.dispatchBudget(ctx, r)
	}
	return ev.run(tctx(t), steps), f
}

// A1436: the gate said ELIGIBLE for a governed write, then the budget is spent: the ESCALATE DISPATCH_BUDGET_EXHAUSTED is recorded, with no grant.
func TestA1436ASpentBudgetOnAGovernedWriteIsARecordOnlyHandoff(t *testing.T) {
	res, f := budgetSpentAfterGate(t, GovernedAnswer{Governed: true, Disposition: finality.Eligible})
	if res.Decision.Outcome() != decide.Escalate {
		t.Fatalf("%s %v, want ESCALATE", res.Decision.Outcome(), codes13(res.Decision))
	}
	if got := codes13(res.Decision); len(got) != 1 || got[0] != "DISPATCH_BUDGET_EXHAUSTED" {
		t.Fatalf("reason codes %v, want [DISPATCH_BUDGET_EXHAUSTED]", got)
	}
	if res.DecisionID != "dec_synth0008" || len(res.GrantIDs) != 0 || len(f.recReqs) != 1 {
		t.Fatalf("decision %q grants %v records %d, want the recorded ESCALATE, no grant, one Record call", res.DecisionID, res.GrantIDs, len(f.recReqs))
	}
}

// The same spent budget on a write the gate does not govern ends the same way.
func TestA1436ASpentBudgetOnAWriteTheGateDoesNotGovernIsARecordedEscalate(t *testing.T) {
	res, f := budgetSpentAfterGate(t, GovernedAnswer{Governed: false})
	if res.Decision.Outcome() != decide.Escalate || res.DecisionID != "dec_synth0008" || len(res.GrantIDs) != 0 || len(f.recReqs) != 1 {
		t.Fatalf("%s decision %q grants %v records %d, want the recorded ESCALATE and no grant", res.Decision.Outcome(), res.DecisionID, res.GrantIDs, len(f.recReqs))
	}
}
