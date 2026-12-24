package orchestrator_test

// OUT-04 (REQ-RES-005; PERD 28.2): the time a WAIT names goes with the move to WAITING, and with no other move. All data is SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func TestTheTimeOfAWaitGoesWithTheMoveToWaitingAlone(t *testing.T) {
	at := time.Date(2026, 10, 1, 9, 30, 0, 0, time.UTC)
	for _, outcome := range []contracts.EnumsV1DecisionOutcome{contracts.EnumsV1DecisionOutcomeWAIT, contracts.EnumsV1DecisionOutcomeREJECT} {
		d := orchestrator.Decision{ID: "dec_BB22", Outcome: outcome, WaitUntil: at}
		read := happy()
		read.decision = d
		r, err := runner(t, read).RunRead(context.Background(), sess, turn)
		if err != nil {
			t.Fatal(err)
		}
		write := newWfakes()
		write.decisions = []orchestrator.Decision{d}
		w, err := newWrite(t, write).RunWrite(context.Background(), sess, turn)
		if err != nil {
			t.Fatal(err)
		}
		for path, changes := range map[string][]orchestrator.Change{"read": r.Changes, "write": w.Changes} {
			for _, ch := range changes {
				want := time.Time{}
				if ch.To == "WAITING" {
					want = at
				}
				if !ch.WaitUntil.Equal(want) {
					t.Errorf("%s, %s, to %s: until %v; want %v", outcome, path, ch.To, ch.WaitUntil, want)
				}
			}
		}
	}
}
