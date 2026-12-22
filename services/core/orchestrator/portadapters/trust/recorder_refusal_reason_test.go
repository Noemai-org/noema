package trustport

// TRU-23 (REQ-TRU-017 (d), REQ-TRU-009; INV-25, INV-03; SYNTHETIC): the Recorder adapter hands the refusal reason to the Writer unchanged, and refuses a reason that is unknown or has no refused
// request, before a transaction opens. These tests use the adapter's own fakes and run anywhere.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestTheRefusalReasonReachesTheWriterUnchanged(t *testing.T) {
	for _, reason := range []string{"", confirm.RefusalBindingMismatch, confirm.RefusalApproverNotEligible} {
		r := dclRequest(t, "REJECT", "NOT_AUTHORIZED")
		r.RefusedRequestID, r.RefusalReason = dclRequestID, reason
		_, w, err := dclRecord(t, r, 0)
		if err != nil || len(w.got) != 1 || w.got[0].RefusedRequestID != dclRequestID || w.got[0].RefusalReason != reason {
			t.Fatalf("reason %q: writer got %+v, %v", reason, w.got, err)
		}
	}
}

func TestAnUnknownRefusalReasonOrOneWithNoRefusedRequestIsRefusedBeforeATransaction(t *testing.T) {
	for name, set := range map[string]func(*intake.RecordRequest){
		"unknown":    func(r *intake.RecordRequest) { r.RefusedRequestID, r.RefusalReason = dclRequestID, "GRANT_INVALID" },
		"no refused": func(r *intake.RecordRequest) { r.RefusalReason = confirm.RefusalApproverNotEligible },
		"lower case": func(r *intake.RecordRequest) {
			r.RefusedRequestID, r.RefusalReason = dclRequestID, "approver_not_eligible"
		},
	} {
		r := dclRequest(t, "REJECT", "NOT_AUTHORIZED")
		set(&r)
		b, w, err := dclRecord(t, r, 0)
		if !errors.Is(err, ErrRecordRequest) || len(w.got) != 0 || len(b.tenants) != 0 {
			t.Errorf("%s: err %v, writer got %d, transactions %d", name, err, len(w.got), len(b.tenants))
		}
	}
}
