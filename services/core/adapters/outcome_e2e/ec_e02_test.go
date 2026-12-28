package outcomee2e_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// EC-E02, REQ-VER-003 (A1549): the write never reached the target and the client gave up. The receipt says OUTCOME_UNKNOWN;
// Outcome verifies by key that the effect is absent: NOT_ACHIEVED/VERIFIED_ABSENT, one RecoveryRequest recorded, and still
// no second write. This is not US-16 (NOT_ACHIEVED with POSTCONDITION_UNVERIFIED after an acknowledged write that created
// nothing): us16_test.go. Delivery of the RecoveryRequest is not claimed (A1433).
func TestEC02TheWriteNeverCommittedSoOutcomeVerifiesItAbsent(t *testing.T) {
	s := newStack(t)
	s.tg.fault(t, onNextWrite(wire.TimeoutBeforeCommit))
	rc := s.dispatch(t)
	if rc.State != controller.StateOutcomeUnknown {
		t.Fatalf("receipt %+v, want OUTCOME_UNKNOWN", rc)
	}
	if received, committed := s.tg.writes(t); received != 1 || committed != 0 {
		t.Fatalf("the target received %d writes and committed %d, want 1 and 0", received, committed)
	}
	res, err := s.verify(t, rc.ReceiptID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != verifier.NotAchieved || res.Reason != verifier.ReasonVerifiedAbsent {
		t.Fatalf("verdict %s/%s, want NOT_ACHIEVED/VERIFIED_ABSENT", res.Verdict, res.Reason)
	}
	if n := s.recoveryFor(t, res.VerdictID); n != 1 {
		t.Fatalf("open recovery requests for the verdict = %d, want 1", n)
	}
	if got := strings.Join(after(s.eventTypes(t), "RECEIPT"), ","); got != "VERIFICATION_READ,VERIFICATION_READ,VERDICT,RECOVERY_REQUESTED" {
		t.Fatalf("events after the receipt: %s", got)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend`); n != 1 {
		t.Fatalf("grant spends = %d: Outcome retried (AGENT-08)", n)
	}
	if received, _ := s.tg.writes(t); received != 1 {
		t.Fatalf("writes received after verification = %d: a blind retry happened (REQ-RCV-002)", received)
	}
	if len(s.tg.effects(t)) != 0 {
		t.Fatal("the target holds an effect although nothing was committed")
	}
}
