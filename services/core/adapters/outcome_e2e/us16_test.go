package outcomee2e_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// US-16, REQ-VER-001, REQ-RCV-001, REQ-RCV-002, INV-04, AGENT-08, AGENT-21; PERD 30.2, A1964 (RCV-02): the write is acknowledged, and after the settle window the target the core reads holds
// nothing. The receipt says ACKNOWLEDGED and the verdict still says NOT_ACHIEVED with POSTCONDITION_UNVERIFIED; one recovery is asked for, one operator alert names the verdict, and neither a second
// verification nor a second delivery of the spent grant sends the write again.
func TestUS16AnAcknowledgedWriteThatHoldsNothingIsNeverASuccessAndNeverResent(t *testing.T) {
	s := newStack(t)
	s.tg.arm(t, "lying_ack", txRecord) // the target's own fault: it says APPLIED and writes nothing
	rc := s.dispatch(t)
	if rc.State != controller.StateAcknowledged {
		t.Fatalf("receipt %+v, want ACKNOWLEDGED: the target said yes", rc)
	}
	if received, committed := s.tg.writes(t); received != 1 || committed != 0 {
		t.Fatalf("the target received %d writes and holds %d effects, want 1 and 0", received, committed)
	}
	res, err := s.verify(t, rc.ReceiptID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != verifier.NotAchieved || res.Reason != verifier.ReasonPostconditionUnchecked {
		t.Fatalf("verdict %s/%s, want NOT_ACHIEVED/POSTCONDITION_UNVERIFIED", res.Verdict, res.Reason)
	}
	if n := s.recoveryFor(t, res.VerdictID); n != 1 {
		t.Fatalf("open recovery requests for the verdict = %d, want 1", n)
	}
	want := "VERIFICATION_READ,VERIFICATION_READ,VERDICT,RECOVERY_REQUESTED,OPS_ALERT_RAISED"
	if got := strings.Join(after(s.eventTypes(t), "RECEIPT"), ","); got != want {
		t.Fatalf("events after the receipt: %s, want %s", got, want)
	}
	if n := s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED' AND object_ref = $1 AND payload IS NULL`, res.VerdictID); n != 1 {
		t.Fatalf("operator alerts that name the verdict = %d, want 1", n)
	}
	s.redeliver(t, rc, res.VerdictID)
	if received, _ := s.tg.writes(t); received != 1 {
		t.Fatalf("writes received in the end = %d: the write was sent again (REQ-RCV-002)", received)
	}
	if n := s.count(t, `SELECT count(*) FROM outcome_verdict WHERE verdict = 'ACHIEVED'`); n != 0 {
		t.Fatalf("%d verdicts say ACHIEVED for a write with no effect", n)
	}
}

// redeliver verifies the receipt again and hands the spent grant to the controller again: the same verdict, a replay, and still one alert.
func (s *stack) redeliver(t *testing.T, rc *controller.Receipt, verdictID string) {
	t.Helper()
	again, err := s.verify(t, rc.ReceiptID)
	if err != nil || again.VerdictID != verdictID {
		t.Fatalf("a second verification: %+v, %v; want the same verdict", again, err)
	}
	out, err := s.ctl.Execute(bg(t), tenant, rc.GrantID)
	if err != nil || !out.Replayed {
		t.Fatalf("the spent grant delivered again: %+v, %v; want a replay", out, err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM grant_spend`: 1, `SELECT count(*) FROM record_event WHERE event_type = 'DISPATCH_ATTEMPTED'`: 1, `SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED'`: 1,
	} {
		if n := s.count(t, q); n != want {
			t.Fatalf("%s = %d after the redeliveries, want %d", q, n, want)
		}
	}
}
