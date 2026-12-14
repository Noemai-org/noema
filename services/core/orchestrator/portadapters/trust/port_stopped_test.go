package trustport_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// SYNTHETIC fixtures only (AGENT-25). A1264: a decision the intake did not record says where it stopped, in a fixed vocabulary and with no value. Proves REQ-TRU-002, INV-16.
func TestDecideReportsWhereAnUnrecordedDecisionStopped(t *testing.T) {
	i := &intentsStub{a: intake.AdmittedIntent{CorrelationID: "c"}}
	var gotOutcome, gotStopped string
	var gotReasons []string
	calls := 0
	p := port(&evalSpy{res: intake.Result{Decision: decisionOf(t, decide.Unknown), FailedBecause: "not_built"}}, i, &recordsStub{})
	p.Stopped = func(outcome, stoppedAt string, reasons []string, _ error) {
		calls++
		gotOutcome, gotStopped, gotReasons = outcome, stoppedAt, reasons
	}
	d, err := p.Decide(ctx(t), sess, "int_ab@1", orchestrator.EvidenceRef{})
	if err != nil || d.ID != "" {
		t.Fatalf("%+v %v", d, err)
	}
	if calls != 1 || gotOutcome != "UNKNOWN" || gotStopped != "not_built" || len(gotReasons) != 1 || gotReasons[0] == "" {
		t.Fatalf("calls=%d outcome=%q stopped=%q reasons=%v", calls, gotOutcome, gotStopped, gotReasons)
	}
}

func TestDecideDoesNotReportARecordedDecision(t *testing.T) {
	i := &intentsStub{a: intake.AdmittedIntent{CorrelationID: "c"}}
	calls := 0
	p := port(&evalSpy{res: intake.Result{Decision: decisionOf(t, decide.Escalate), DecisionID: "dec_7"}}, i, &recordsStub{})
	p.Stopped = func(string, string, []string, error) { calls++ }
	if _, err := p.Decide(ctx(t), sess, "int_ab@1", orchestrator.EvidenceRef{}); err != nil || calls != 0 {
		t.Fatalf("calls=%d %v", calls, err)
	}
}
