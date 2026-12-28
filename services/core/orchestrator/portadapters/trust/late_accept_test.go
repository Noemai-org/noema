package trustport_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type lateAccepter interface {
	LateAccept(context.Context, intake.AdmittedIntent, string) (intake.Confirmation, bool, error)
}

func lateOf(t *testing.T, st *cpStore) (intake.Confirmation, bool, error) {
	t.Helper()
	return lateWith(t, st, "sha256:ff")
}

func lateWith(t *testing.T, st *cpStore, evidence string) (intake.Confirmation, bool, error) {
	t.Helper()
	p, ok := any(cpBuild(t, "SELF", st).path).(lateAccepter)
	if !ok {
		t.Fatal("the confirmation path cannot say that an ACCEPT came late")
	}
	return p.LateAccept(cpCtx(t), cpAdmitted(), evidence)
}

// US-18 (REQ-TRU-009, INV-25, A897): an eligible, timely ACCEPT given for other evidence is late. The answer names its request and nothing else.
func TestAnAcceptGivenForOtherEvidenceIsLate(t *testing.T) {
	got, late, err := lateOf(t, &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
	if err != nil || !late || got != (intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: "cfr_1"}) {
		t.Fatalf("got %+v, late %v, %v", got, late, err)
	}
}

func TestNothingElseIsALateAccept(t *testing.T) {
	declined, after := cpAccept("prn_1"), cpAccept("prn_1")
	declined.Response, after.At = confirm.Decline, cpNow.Add(1000*time.Hour).Unix()
	otherIntent := cpAnswered("SELF", cpAccept("prn_1"))
	otherIntent.Request.Binding.IntentHash = "sha256:00"
	same := &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true}
	if got, late, err := lateWith(t, same, "sha256:cc"); late || err != nil || got != (intake.Confirmation{}) {
		t.Errorf("the same evidence: %+v, late %v, %v", got, late, err)
	}
	if got, late, err := lateWith(t, same, ""); late || err != nil || got != (intake.Confirmation{}) {
		t.Errorf("no evidence digest: %+v, late %v, %v", got, late, err)
	}
	for name, st := range map[string]*cpStore{
		"no request":                   {},
		"no answer yet":                {req: cpOpen("SELF"), found: true},
		"a decline":                    {req: cpAnswered("SELF", declined), found: true},
		"answered after it ended":      {req: cpAnswered("SELF", after), found: true},
		"a person who may not approve": {req: cpAnswered("SELF", cpAccept("prn_9")), found: true},
		"a request for another intent": {req: otherIntent, found: true},
	} {
		if got, late, err := lateOf(t, st); late || err != nil || got != (intake.Confirmation{}) {
			t.Errorf("%s: %+v, late %v, %v; want no late ACCEPT", name, got, late, err)
		}
	}
}

func TestAStoreThatCannotBeReadIsAnErrorNotAnEarlyAccept(t *testing.T) {
	broken := errors.New("synthetic")
	if _, late, err := lateOf(t, &cpStore{err: broken}); late || !errors.Is(err, broken) {
		t.Errorf("late %v, %v; want the error", late, err)
	}
}
