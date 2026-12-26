package request_test

// OBS-06 · A1790(a) (interim, relayed; REQ-SEC-005, REQ-AUD-006, REQ-OBS-001, REQ-VER-001; INV-04, AGENT-21, AGENT-13). In the composed core a stored receipt that was tampered with after it
// was written is refused here, with ErrReceiptNotVerified, before the verifier sees it, so the verifier's SECURITY_EVENT SIGNATURE_INVALID never exists for it. The request source therefore
// raises the alarm itself, through the StoredReceiptAlarm port, for a receipt whose signature check said INVALID, and for no other. The refusal stands whatever the alarm answers. All data is
// SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

type alarmFake struct {
	got   []verifier.Receipt
	err   error
	order *[]string
}

func (a *alarmFake) RaiseStoredReceiptInvalid(_ context.Context, r verifier.Receipt) error {
	a.got = append(a.got, r)
	if a.order != nil {
		*a.order = append(*a.order, "alarm")
	}
	return a.err
}

// REQ-SEC-005, INV-04: an INVALID stored receipt is refused as before, and the alarm is raised once, for that receipt as stored.
func TestAForgedStoredReceiptRaisesTheAlarmOnceAndIsStillRefused(t *testing.T) {
	r := newRig()
	r.sg.res = verifier.AuthInvalid
	got, err := r.call()
	if !errors.Is(err, request.ErrReceiptNotVerified) || got.ReceiptID != "" {
		t.Fatalf("got (%+v, %v), want ErrReceiptNotVerified and no request", got, err)
	}
	if len(r.al.got) != 1 {
		t.Fatalf("the alarm was raised %d times; want once", len(r.al.got))
	}
	a := r.al.got[0]
	if a.ReceiptID != rcpt || a.TenantID != tenant || a.GrantID != grantID || a.CorrelationID != "corr_1" || a.Attempt != 1 || string(a.Document) != `{"d":1}` {
		t.Errorf("the alarm was given %+v, want the receipt as stored", a)
	}
}

// AGENT-21: nothing but an INVALID check raises it: a VALID receipt, a check that could not tell, and a check that was not run raise nothing.
func TestOnlyAnInvalidCheckRaisesTheAlarm(t *testing.T) {
	r := newRig()
	if _, err := r.call(); err != nil || len(r.al.got) != 0 {
		t.Fatalf("a VALID receipt: err %v, alarms %d", err, len(r.al.got))
	}
	r = newRig()
	r.sg.err = errBoom
	if _, err := r.call(); !errors.Is(err, errBoom) || len(r.al.got) != 0 {
		t.Fatalf("a check that could not tell: err %v, alarms %d", err, len(r.al.got))
	}
	r = newRig()
	r.sg.res = verifier.AuthNotChecked
	if _, err := r.call(); !errors.Is(err, request.ErrReceiptNotVerified) || len(r.al.got) != 0 {
		t.Fatalf("a check that was not run: err %v, alarms %d", err, len(r.al.got))
	}
}

// INV-12: a fact of another tenant or grant is refused before the signature is checked, so it raises nothing.
func TestARefusalBeforeTheSignatureCheckRaisesNothing(t *testing.T) {
	r := newRig()
	r.sg.res = verifier.AuthInvalid
	r.rd.facts.Receipt.TenantID = "ten_bb"
	if _, err := r.call(); !errors.Is(err, request.ErrMismatch) || len(r.al.got) != 0 {
		t.Fatalf("err %v, alarms %d; want ErrMismatch and none", err, len(r.al.got))
	}
}

// REQ-SEC-005: a receipt with its signature columns blanked is INVALID too and is refused as unsigned; the alarm is raised for it, so blanking the signature is no way to stay silent.
func TestAStoredReceiptWithItsSignatureBlankedRaisesTheAlarm(t *testing.T) {
	r := newRig()
	r.sg.res = verifier.AuthInvalid
	r.rd.facts.Receipt.SigValue = ""
	got, err := r.call()
	if !errors.Is(err, request.ErrReceiptUnsigned) || got.ReceiptID != "" || len(r.al.got) != 1 {
		t.Fatalf("got (%+v, %v) with %d alarms; want ErrReceiptUnsigned, no request and one alarm", got, err, len(r.al.got))
	}
}

// EC-E16, AGENT-07: if the alarm cannot be written the refusal still stands, no request is built, and the failure is returned with it (never swallowed).
func TestAFailedAlarmKeepsTheRefusalAndIsReturned(t *testing.T) {
	r := newRig()
	r.sg.res = verifier.AuthInvalid
	r.al.err = errBoom
	got, err := r.call()
	if got.ReceiptID != "" || !errors.Is(err, request.ErrReceiptNotVerified) || !errors.Is(err, errBoom) {
		t.Fatalf("got (%+v, %v); want no request, ErrReceiptNotVerified and the alarm's failure", got, err)
	}
}

// The alarm does not depend on the rest of the build: a pack that cannot be read, or an id that cannot be made, does not hide a forged receipt.
func TestAForgedReceiptRaisesTheAlarmEvenWhenTheRestOfTheBuildFails(t *testing.T) {
	r := newRig()
	r.sg.res = verifier.AuthInvalid
	r.oc.err = errBoom
	if _, err := r.call(); !errors.Is(err, errBoom) || len(r.al.got) != 1 {
		t.Fatalf("err %v, alarms %d; want the pack's failure and one alarm", err, len(r.al.got))
	}
	r = newRig()
	r.sg.res = verifier.AuthInvalid
	r.ids.err = errBoom
	if _, err := r.call(); !errors.Is(err, errBoom) || len(r.al.got) != 1 {
		t.Fatalf("err %v, alarms %d; want the id failure and one alarm", err, len(r.al.got))
	}
}

// An unusable source reads nothing: a source with no alarm is as unusable as one with no reader (a forged receipt must never be refused silently).
func TestASourceWithNoAlarmIsUnusable(t *testing.T) {
	r := newRig()
	s := r.src()
	s.Alarm = nil
	if _, err := s.For(context.Background(), tenant, grantID); !errors.Is(err, request.ErrIncomplete) || r.rd.callsTo != 0 {
		t.Fatalf("err %v, reads %d; want ErrIncomplete and no read", err, r.rd.callsTo)
	}
}

// The cause the event carries is fixed text (AGENT-13): it names no identifier, no key and no signature.
func TestTheCauseIsFixedText(t *testing.T) {
	if request.CauseStoredReceiptFailedReverification != "stored receipt failed re-verification" {
		t.Fatalf("cause = %q", request.CauseStoredReceiptFailedReverification)
	}
}

// REQ-SEC-005, INV-04, AGENT-21 (SR condition 1 of noema#1636): the receipt's signature covers its logical_action (receiptsig), so a stored receipt whose logical_action column was
// changed after it was written is a tamper that the signature check sees. It is checked before that column is compared with the capability, so the tamper raises the alarm and is
// still refused; it is not left silent behind ErrMismatch.
func TestATamperedLogicalActionColumnRaisesTheAlarmAndIsRefused(t *testing.T) {
	r := newRig()
	r.sg.res = verifier.AuthInvalid
	r.rd.facts.Receipt.LogicalAction = "another.capability"
	got, err := r.call()
	if got.ReceiptID != "" || !errors.Is(err, request.ErrReceiptNotVerified) || len(r.al.got) != 1 {
		t.Fatalf("got (%+v, %v) with %d alarms; want no request, ErrReceiptNotVerified and one alarm", got, err, len(r.al.got))
	}
}

// INV-12: a receipt whose column differs from the capability and whose signature is VALID is a reader fault, not a forgery: refused as a mismatch, and nothing is raised. The same holds for an
// intent hash that differs between the grant and the decision (neither is a receipt column).
func TestAMismatchWithAValidSignatureRaisesNothing(t *testing.T) {
	r := newRig()
	r.rd.facts.Receipt.LogicalAction = "another.capability"
	if _, err := r.call(); !errors.Is(err, request.ErrMismatch) || len(r.al.got) != 0 {
		t.Fatalf("a logical action that differs: err %v, alarms %d; want ErrMismatch and none", err, len(r.al.got))
	}
	r = newRig()
	r.rd.facts.GrantIntentHash = "sha256:other"
	if _, err := r.call(); !errors.Is(err, request.ErrMismatch) || len(r.al.got) != 0 {
		t.Fatalf("an intent hash that differs: err %v, alarms %d; want ErrMismatch and none", err, len(r.al.got))
	}
}

// INV-12, AGENT-21: the intent hash of the grant and of the decision are not receipt columns, so a difference there with an INVALID receipt still raises the alarm for the receipt (the
// check says what is true of the receipt, whatever else is wrong with the facts).
func TestAnInvalidReceiptWithAnIntentHashMismatchStillRaisesTheAlarm(t *testing.T) {
	r := newRig()
	r.sg.res = verifier.AuthInvalid
	r.rd.facts.GrantIntentHash = "sha256:other"
	if _, err := r.call(); !errors.Is(err, request.ErrReceiptNotVerified) || len(r.al.got) != 1 {
		t.Fatalf("err %v, alarms %d; want ErrReceiptNotVerified and one alarm", err, len(r.al.got))
	}
}
