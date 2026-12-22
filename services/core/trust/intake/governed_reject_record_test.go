package intake

// A1471 (REQ-TRU-014, REQ-TRU-002; INV-07, INV-25; EC-E16; SYNTHETIC): a REJECT from the governed gate of T11 is reached after the evidence was sealed and the policy was read, so the basis
// the builder attaches to it is complete. The Record port refuses a turn id on a decision with a complete basis (only an early refusal names a turn), so the request for this REJECT
// carries no turn id, as the ESCALATE of the same gate does. A request with a turn id here is refused, the decision is not recorded, and the evaluation ends in UNKNOWN.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
)

func TestAGovernedRejectIsRecordedWithItsCompleteBasisAndNoTurn(t *testing.T) {
	f := newFake13()
	f.rec = RecordResult{DecisionID: "dec_synth0009"}
	f.authorized = []string{capCase}
	ev := newEval13(t, f)
	ev.svc.Governed = &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Reject, ReasonCode: gHandoffReason}}
	ev.classification = "REJECTED_CONFIRMED"
	ev.req.TurnID = turnSynth
	steps := ev.lateSteps()
	steps[decide.T11Policy-1] = governedStep(ev)
	res := ev.run(tctx(t), steps)
	if res.Decision.Outcome() != decide.Reject || res.DecisionID != "dec_synth0009" {
		t.Fatalf("%s ID %q (%v), want a recorded REJECT", res.Decision.Outcome(), res.DecisionID, codes13(res.Decision))
	}
	if len(f.recReqs) != 1 {
		t.Fatalf("Record called %d times, want once", len(f.recReqs))
	}
	r := f.recReqs[0]
	if !r.Decision.HasCompleteBasis() {
		t.Fatalf("the basis %+v is not complete, so this is not the case the Record port refuses a turn on", r.Decision.Basis())
	}
	if r.TurnID != "" {
		t.Errorf("a decision with a complete basis names turn %q; the Record port refuses it", r.TurnID)
	}
	if len(r.Steps) != 0 || r.PlanHash != "" {
		t.Errorf("a refusal carries no step and no plan")
	}
}
