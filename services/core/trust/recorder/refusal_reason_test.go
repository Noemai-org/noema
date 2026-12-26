package recorder_test

// TRU-23 (REQ-TRU-017 (d), REQ-TRU-009, REQ-AUD-001; INV-25, INV-03; SYNTHETIC): the SECURITY_EVENT CONFIRMATION_REFUSED gives the reason the refusal was for. Empty is the binding mismatch of
// A897 and the event is byte for byte what it was; APPROVER_NOT_ELIGIBLE is the refusal of an approval whose approver's or initiator's authority was not in force at the grant. Any other reason,
// and a reason with no refused request, is ErrRequest and nothing is written.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func refusedRequest(t *testing.T, w *world, reason string, named bool) recorder.Request {
	t.Helper()
	b := evaluatedWith(t, "evs_01ABC", "3.1")
	code, err := decide.Core("NOT_AUTHORIZED")
	if err != nil {
		t.Fatal(err)
	}
	d, err := resolved(t).Reject(pass, code)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	r := request(t, d, b)
	if named {
		r.RefusedRequestID = w.openRequest(t)
	}
	r.RefusalReason = reason
	return r
}

func TestTheRefusalEventNamesTheReasonItWasRefusedFor(t *testing.T) {
	for _, c := range []struct{ given, want string }{
		{"", "CONFIRMATION_BINDING_MISMATCH"},
		{confirm.RefusalBindingMismatch, "CONFIRMATION_BINDING_MISMATCH"},
		{confirm.RefusalApproverNotEligible, "APPROVER_NOT_ELIGIBLE"},
	} {
		w := newWorld(t)
		r := refusedRequest(t, w, c.given, true)
		res, err := w.write(t, r, true)
		if err != nil || res.Record.Outcome != "REJECT" || len(res.Grants) != 0 {
			t.Fatalf("reason %q: %v, %+v", c.given, err, res.Record)
		}
		se := w.eventsOf(t, "SECURITY_EVENT")
		if len(se) != 1 || payloadOf(t, se[0])["refusal_reason"] != c.want || payloadOf(t, se[0])["confirmation_request_id"] != r.RefusedRequestID {
			t.Errorf("reason %q: SECURITY_EVENT events %v, want refusal_reason %s", c.given, se, c.want)
		}
	}
}

func TestAnUnknownReasonOrAReasonWithNoRefusedRequestWritesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		reason string
		named  bool
	}{
		"unknown":    {"GRANT_INVALID", true},
		"lower case": {"approver_not_eligible", true},
		"no request": {confirm.RefusalApproverNotEligible, false},
	} {
		w := newWorld(t)
		r := refusedRequest(t, w, c.reason, c.named)
		if _, err := w.write(t, r, true); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: err %v, want ErrRequest", name, err)
		}
		if n := len(w.eventsOf(t, "SECURITY_EVENT", "DECISION_MADE")); n != 0 {
			t.Errorf("%s: %d events written", name, n)
		}
	}
}
