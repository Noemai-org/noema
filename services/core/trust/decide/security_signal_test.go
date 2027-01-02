package decide_test

// TRU-14, A2411 (REQ-TRU-001, REQ-TRU-002; INV-01, INV-03; SYNTHETIC): SECURITY_SIGNAL. A proven signal is REFUSE (a REJECT at the first gate that may refuse), an unresolved one is HOLD (an UNKNOWN before
// the evidence), each naming the one closed reason, and the two are never the same decision as the kill switch's.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestA2411AProvenSignalIsARejectWithTheOneReason(t *testing.T) {
	d, err := decide.RefuseOnSecuritySignal(3)
	if err != nil {
		t.Fatal(err)
	}
	if d.Outcome() != decide.Reject || len(d.Reasons()) != 1 || d.Reasons()[0].String() != decide.ReasonSecuritySignal || d.StoppedByKillSwitch() || d.HeldBySecuritySignal() {
		t.Errorf("a proven signal is %s %v; want REJECT SECURITY_SIGNAL, and neither the switch's stop nor a hold", d.Outcome(), d.Reasons())
	}
	if d.IntentVersion() != 3 {
		t.Errorf("the decision is for intent version %d, want 3", d.IntentVersion())
	}
}

func TestA2411AnUnresolvedSignalIsAnUnknownHoldBeforeTheEvidence(t *testing.T) {
	d, err := decide.HoldOnSecuritySignal(2)
	if err != nil {
		t.Fatal(err)
	}
	if d.Outcome() != decide.Unknown || d.HasCompleteBasis() || !d.HeldBySecuritySignal() || d.StoppedByKillSwitch() || len(d.Reasons()) != 1 || d.Reasons()[0].String() != decide.ReasonSecuritySignal {
		t.Errorf("an unresolved signal is %s %v; want UNKNOWN SECURITY_SIGNAL with no basis, a hold, and not the switch's stop", d.Outcome(), d.Reasons())
	}
}
