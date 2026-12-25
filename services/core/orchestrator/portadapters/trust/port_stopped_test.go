package trustport_test

import (
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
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

// INV-21 (OUT-04): an evaluation that the Record contradicts is told apart from one that could not be made: no repeat of it can answer otherwise. Any other failure can pass.
func TestDecideSaysWhenTheRecordHoldsAnotherDecisionForTheInput(t *testing.T) {
	i := &intentsStub{a: intake.AdmittedIntent{CorrelationID: "c"}}
	conflict := fmt.Errorf("%w: %w", trustport.ErrRecordConflict, recorder.ErrDecisionConflict)
	for name, c := range map[string]struct {
		cause error
		want  bool
	}{"the Record holds another": {conflict, true}, "the commit failed": {trustport.ErrCommit, false}, "no cause": {nil, false}} {
		p := port(&evalSpy{res: intake.Result{Decision: decisionOf(t, decide.Unknown), FailedBecause: "RECORD", FailedError: c.cause}}, i, &recordsStub{})
		d, err := p.Decide(ctx(t), sess, "int_ab@1", orchestrator.EvidenceRef{})
		if err != nil || d.ID != "" || d.Contradicted != c.want {
			t.Errorf("%s: %+v, %v", name, d, err)
		}
	}
	p := port(&evalSpy{res: intake.Result{Decision: decisionOf(t, decide.Escalate), DecisionID: "dec_7", FailedError: conflict}}, i, &recordsStub{})
	if d, err := p.Decide(ctx(t), sess, "int_ab@1", orchestrator.EvidenceRef{}); err != nil || d.Contradicted {
		t.Errorf("a recorded decision: %+v, %v", d, err)
	}
}
