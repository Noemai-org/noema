package trustport_test

// TRU-RELEASE-2c, A2137 (INV-03, INV-16; SoT v1.18 §39): the Trust port marks the decision it hands the orchestrator for a SHADOW case, so the runner can end the case in SHADOWED. The outcome stays UNKNOWN
// (a consumer that ignores the mark never acts) and a case that is not SHADOW is never marked. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestAShadowDecisionCarriesTheMarkAndAnOrdinaryOneNever(t *testing.T) {
	i := &intentsStub{a: intake.AdmittedIntent{CorrelationID: "c"}}
	for _, out := range []decide.Outcome{decide.Allow, decide.Confirm} {
		d, err := port(&evalSpy{res: intake.Result{Decision: decisionOf(t, out), DecisionID: "dec_9", Shadow: true}}, i, &recordsStub{}).Decide(ctx(t), sess, "int_ab@1", orchestrator.EvidenceRef{})
		if err != nil || !d.Shadow || d.ID != "dec_9" || d.Outcome != contracts.EnumsV1DecisionOutcomeUNKNOWN {
			t.Fatalf("%s: %+v %v", out, d, err)
		}
	}
	for _, out := range []decide.Outcome{decide.Reject, decide.Wait, decide.Escalate} {
		d, err := port(&evalSpy{res: intake.Result{Decision: decisionOf(t, out), DecisionID: "dec_9"}}, i, &recordsStub{}).Decide(ctx(t), sess, "int_ab@1", orchestrator.EvidenceRef{})
		if err != nil || d.Shadow {
			t.Fatalf("%s: %+v %v", out, d, err)
		}
	}
	d, err := port(&evalSpy{res: intake.Result{Decision: decisionOf(t, decide.Allow), DecisionID: "dec_9", GrantIDs: []string{"gr_1"}}}, i, &recordsStub{}).Decide(ctx(t), sess, "int_ab@1", orchestrator.EvidenceRef{})
	if err != nil || d.Shadow || len(d.GrantIDs) != 1 {
		t.Fatalf("an allowed write: %+v %v", d, err)
	}
}
