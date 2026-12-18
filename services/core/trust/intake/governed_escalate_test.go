package intake

// A1405 (REQ-TRU-014, INV-07, INV-21; EC-E16; SYNTHETIC): an ESCALATE from the governed gate is a Record-only handoff. The result says so (Governed), and the decision on the Record carries the
// pack reason code, the evidence reference, the intent reference, the correlation id and the policy version, which is what the handoff is read from. An ESCALATE of any other step is not marked.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
)

const gHandoffReason = "x.reason.finality_not_established"

// governedEscalated runs T11's governed gate on the f13 ports with the given answer and takes the evaluation through the Record of its ESCALATE.
func governedEscalated(t *testing.T, g Governed, f *f13) Result {
	t.Helper()
	ev := newEval13(t, f)
	ev.svc.Governed = g
	ev.classification = "REJECTED_CONFIRMED"
	f.authorized = []string{capCase}
	steps := ev.lateSteps()
	steps[decide.T11Policy-1] = governedStep(ev)
	return ev.run(tctx(t), steps)
}

func TestAGovernedEscalateIsMarkedGovernedAndItsRecordCarriesTheHandoffFacts(t *testing.T) {
	for _, disp := range []finality.Disposition{finality.Escalate, finality.Wait} {
		f := newFake13()
		f.rec = RecordResult{DecisionID: "dec_synth0007"}
		res := governedEscalated(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: disp, ReasonCode: gHandoffReason}}, f)
		if res.Decision.Outcome() != decide.Escalate || res.DecisionID != "dec_synth0007" {
			t.Fatalf("%s: %s ID %q (%v), want a recorded ESCALATE", disp, res.Decision.Outcome(), res.DecisionID, codes13(res.Decision))
		}
		if !res.Governed {
			t.Errorf("%s: the result does not say the ESCALATE came from the governed gate", disp)
		}
		if len(f.recReqs) != 1 {
			t.Fatalf("%s: Record called %d times, want once", disp, len(f.recReqs))
		}
		r := f.recReqs[0]
		basis := r.Decision.Basis()
		if got := codes13(r.Decision); len(got) != 1 || got[0] != gHandoffReason {
			t.Errorf("%s: reason codes %v, want [%s]", disp, got, gHandoffReason)
		}
		if basis.EvidenceSnapshotID == "" || len(basis.PolicyRules) == 0 || basis.PolicyRules[0].Version == "" {
			t.Errorf("%s: the basis %+v lacks the evidence reference or the policy version", disp, basis)
		}
		if r.IntentID == "" || r.IntentVersion == 0 || r.IntentHash == "" || r.CorrelationID != "corr_synth0001" || r.BasisDigest == "" {
			t.Errorf("%s: record request intent %q v%d hash %q correlation %q digest %q; want all of them", disp, r.IntentID, r.IntentVersion, r.IntentHash, r.CorrelationID, r.BasisDigest)
		}
		if len(r.Steps) != 0 || r.PlanHash != "" {
			t.Errorf("%s: a handoff carries no step and no plan", disp)
		}
	}
}

func TestAnEscalateThatIsNotTheGovernedGatesIsNotMarkedGoverned(t *testing.T) {
	f := newFake13()
	f.rec = RecordResult{DecisionID: "dec_synth0007"}
	_, res := escalatedAtT12(t, f)
	if res.Decision.Outcome() != decide.Escalate || res.Governed {
		t.Fatalf("%s governed %t, want an ESCALATE that is not marked governed", res.Decision.Outcome(), res.Governed)
	}
}

// governedStep is T11's governed gate as a step: the gate's refusal or handoff stops the evaluation, anything else goes on.
func governedStep(ev *evaluation) func(context.Context) decide.StepResult {
	return func(ctx context.Context) decide.StepResult {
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
}
