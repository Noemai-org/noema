package outcomee2e_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// INV-04, INV-07, REQ-VER-001, REQ-RCV-002, REQ-EXE-007 (moved from the case system by A2310): the target answers a failure. An answer is not an outcome: a 5xx or a 429 is unknown whether or not the write was
// made, and Outcome's own read says which. A refusal says the target wrote nothing, and is never ACHIEVED. In every row there is one dispatch and no second write (AGENT-08).
func TestAFailureAnswerIsNeverReadAsTheOutcome(t *testing.T) {
	for kind, want := range map[string]struct {
		state   controller.ExecutionState
		verdict verifier.Verdict
		effects int
	}{
		"commit_then_fail": {controller.StateOutcomeUnknown, verifier.Achieved, 1},
		"unavailable":      {controller.StateOutcomeUnknown, verifier.NotAchieved, 0},
		"rate_limited":     {controller.StateOutcomeUnknown, verifier.NotAchieved, 0}, // the connector contract has no refusal for a 429, so it is unknown: the stricter reading
		"key_collision":    {controller.StateRejectedByTarget, verifier.NotAchieved, 0},
	} {
		t.Run(kind, func(t *testing.T) {
			s := newStack(t)
			s.tg.arm(t, kind, txRecord)
			rc := s.dispatch(t)
			if rc.State != want.state {
				t.Errorf("receipt %s (%s, %q), want %s", rc.State, rc.TransportResult, rc.RawCode, want.state)
			}
			res, err := s.verify(t, rc.ReceiptID)
			if err != nil {
				t.Fatal(err)
			}
			if res.Verdict != want.verdict {
				t.Errorf("verdict %s/%s, want %s", res.Verdict, res.Reason, want.verdict)
			}
			if n := len(s.tg.effects(t)); n != want.effects {
				t.Errorf("the target holds %d effects, want %d", n, want.effects)
			}
			if n := s.count(t, `SELECT count(*) FROM grant_spend`); n != 1 {
				t.Errorf("grant spends = %d: a failure answer started a second write (AGENT-08)", n)
			}
			if n := s.eventCounts(t)["SECURITY_EVENT"]; (kind == "key_collision") != (n == 1) {
				t.Errorf("%d security events; only a reused key raises one (EC-E06)", n)
			}
			s.chainClean(t)
		})
	}
}
