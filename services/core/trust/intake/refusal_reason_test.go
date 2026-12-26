package intake

// TRU-23 (REQ-TRU-017 (d), REQ-TRU-009; INV-25, INV-03; SYNTHETIC): a Refused answer carries the reason it was refused for, and the Record is given that reason. The only reasons are the two
// of confirm.RefusalReasonKnown; an empty reason is the binding mismatch of A897, byte for byte as before.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestARefusedAnswerCarriesItsReasonToTheRecord(t *testing.T) {
	for _, reason := range []string{"", confirm.RefusalBindingMismatch, confirm.RefusalApproverNotEligible} {
		f := newFake13()
		f.conf = Confirmation{Status: ConfirmationRefused, RequestID: "cfr_synth0001", RefusalReason: reason}
		f.rec = RecordResult{DecisionID: "dec_synth0002"}
		res := run13(t, newEval13(t, f))
		if res.Decision.Outcome() != decide.Reject {
			t.Fatalf("reason %q: %s, want REJECT", reason, res.Decision.Outcome())
		}
		if r := rec0(t, f); r.RefusedRequestID != "cfr_synth0001" || r.RefusalReason != reason || len(r.Steps) != 0 {
			t.Errorf("reason %q: recorded %+v, want the refused request and the same reason", reason, r)
		}
	}
}

func TestARefusedAnswerWithAnotherReasonIsUnknownAndNotRecorded(t *testing.T) {
	for _, bad := range []string{"GRANT_INVALID", "approver_not_eligible", "NOT_AUTHORIZED", " "} {
		f := newFake13()
		f.conf = Confirmation{Status: ConfirmationRefused, RequestID: "cfr_synth0001", RefusalReason: bad}
		f.rec = RecordResult{DecisionID: "dec_synth0002"}
		res := run13(t, newEval13(t, f))
		wantUnknown(t, "refused with reason "+bad, res, "INTERNAL_ERROR", decide.T13Confirmation, decide.StepFailed)
		if f.called("Recorder.Record") != 0 {
			t.Errorf("%q: the recorder was called: %v", bad, f.calls)
		}
	}
}

// A reason on any answer but a refusal is not an answer.
func TestAReasonOnAnythingButARefusalIsUnknown(t *testing.T) {
	f := newFake13()
	f.conf = Confirmation{Status: ConfirmationDeclined, RequestID: "cfr_synth0001", RefusalReason: confirm.RefusalApproverNotEligible}
	f.rec = RecordResult{DecisionID: "dec_synth0002"}
	res := run13(t, newEval13(t, f))
	wantUnknown(t, "a decline with a reason", res, "INTERNAL_ERROR", decide.T13Confirmation, decide.StepFailed)
}
