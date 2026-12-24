package intake

// RCV-02, ruling A1549 D-2 (PERD 30.2; REQ-RCV-001, REQ-RCV-002; US-16, EC-E04; INV-04, AGENT-08, AGENT-21; SYNTHETIC): a write the target acknowledged and whose effect it does not show is
// decided ESCALATE at T12, whatever the retry safety and the number of attempts so far. It is never given another grant.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
)

func unverifiedEv(t *testing.T, f *fake) *evaluation {
	t.Helper()
	ev := newEv(t, f).withCapability(tWriteCap)
	ev.intent.TargetRef, ev.intent.CorrelationID = "txn_synth0001", "corr_synth0001"
	return ev
}

// PERD 30.2, "any attempts": ESCALATE with room left in the budget, at the limit and over it.
func TestA1549AnAcknowledgedWriteWithNoEffectEscalatesWhateverTheAttempts(t *testing.T) {
	for _, c := range []DispatchCount{{Used: 1, Limit: 2}, {Used: 2, Limit: 2}, {Used: 3, Limit: 2}, {Used: 1, Limit: 100}} {
		c.PostconditionUnverified = true
		d, trace := run(t, unverifiedEv(t, &fake{dispatch: c}), decide.T12Clocks)
		stopped(t, "an unverified postcondition", d, trace, decide.T12Clocks, decide.Escalate, []string{"INSUFFICIENT_EVIDENCE"}, escalateAtT12)
	}
}

// The other row of the table is unchanged: a write whose effect is absent and that the target never acknowledged may be decided again within the budget.
func TestA1549AWriteThatWasNotAcknowledgedStillGoesOnWithinTheBudget(t *testing.T) {
	_, trace := run(t, unverifiedEv(t, &fake{dispatch: DispatchCount{Used: 1, Limit: 2}}), decide.T12Clocks)
	wentOn(t, "one dispatch, not acknowledged", trace, decide.T12Clocks)
}

// A count that cannot be believed is a failure and not a decision, whatever the flag says.
func TestA1549AnUnusableCountStillFailsClosed(t *testing.T) {
	for name, c := range map[string]DispatchCount{"no limit": {Used: 1}, "a negative use": {Used: -1, Limit: 2}} {
		c.PostconditionUnverified = true
		d, trace := run(t, unverifiedEv(t, &fake{dispatch: c}), decide.T12Clocks)
		failedClosed(t, name, d, trace, decide.T12Clocks)
	}
}

// A1436, A1405: for a governed write the ESCALATE is a Record-only handoff, like every ESCALATE of one. It is recorded, and no grant comes with it.
func TestA1549TheEscalateOfAGovernedWriteIsARecordOnlyHandoffWithNoGrant(t *testing.T) {
	for _, governed := range []bool{true, false} {
		ans := GovernedAnswer{Governed: governed}
		if governed {
			ans.Disposition = finality.Eligible
		}
		res, f := t12AfterGate(t, ans, DispatchCount{Used: 1, Limit: 2, PostconditionUnverified: true})
		if res.Decision.Outcome() != decide.Escalate || !reflect.DeepEqual(codes13(res.Decision), []string{"INSUFFICIENT_EVIDENCE"}) {
			t.Fatalf("governed %t: %s %v, want ESCALATE INSUFFICIENT_EVIDENCE", governed, res.Decision.Outcome(), codes13(res.Decision))
		}
		if res.Governed != governed || res.DecisionID != "dec_synth0008" || len(res.GrantIDs) != 0 || len(f.recReqs) != 1 {
			t.Fatalf("governed %t: %+v with %d Record calls, want the recorded ESCALATE and no grant", governed, res, len(f.recReqs))
		}
	}
}
