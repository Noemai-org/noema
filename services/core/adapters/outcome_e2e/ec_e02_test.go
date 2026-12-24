package outcomee2e_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// EC-E02, REQ-VER-003 (A1549): the write never reached the target and the client gave up. The receipt says OUTCOME_UNKNOWN;
// Outcome verifies by key that the effect is absent: NOT_ACHIEVED/VERIFIED_ABSENT, one RecoveryRequest recorded, and still
// no second create. This is not US-16 (NOT_ACHIEVED with POSTCONDITION_UNVERIFIED after an acknowledged write that created
// nothing): that needs a mock-case fault effect IL adds (D-4). Delivery of the RecoveryRequest is not claimed (A1433).
func TestEC02TheWriteNeverCommittedSoOutcomeVerifiesItAbsent(t *testing.T) {
	s := newStack(t, startMockCase(t))
	s.bench.loadPlan(t, planWith(t, "fp_case_create_timeout_before_commit_v1", fault("create_case", "TIMEOUT_BEFORE_COMMIT", map[string]any{"delay_ms": 3500})))
	rc := s.dispatch(t)
	if rc.State != controller.StateOutcomeUnknown {
		t.Fatalf("receipt %+v, want OUTCOME_UNKNOWN", rc)
	}
	if received, committed := creates(s.bench.commands(t), theKey()); received != 1 || committed != 0 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 0", received, committed)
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
	if received, _ := creates(s.bench.commands(t), theKey()); received != 1 {
		t.Fatalf("creates received after verification = %d: a blind retry happened (REQ-RCV-002)", received)
	}
	if len(s.bench.cases(t)) != 0 {
		t.Fatal("the target holds a case although nothing was committed")
	}
}
