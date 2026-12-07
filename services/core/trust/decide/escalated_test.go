package decide_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// A814 item 2: a CLARIFY is turned into the ESCALATE of exhausted rounds, with the same intent version and authority and without the question.
func TestAClarifyIsEscalatedForExhaustedRoundsWithoutItsQuestion(t *testing.T) {
	r := reason("ROUNDS_EXHAUSTED")
	clarify := decisionFor(decide.Clarify)
	got, err := clarify.Escalated(r)
	if err != nil {
		t.Fatalf("Escalated: %v", err)
	}
	if got.Outcome() != decide.Escalate || got.Clarification() != nil || got.Authority() != clarify.Authority() || got.IntentVersion() != clarify.IntentVersion() {
		t.Errorf("escalated %+v from %+v", got, clarify)
	}
	if rs := got.Reasons(); len(rs) != 1 || rs[0].String() != "ROUNDS_EXHAUSTED" {
		t.Errorf("reasons %v; want ROUNDS_EXHAUSTED alone", rs)
	}
}

func TestOnlyAClarifyIsEscalatedForExhaustedRounds(t *testing.T) {
	r := reason("ROUNDS_EXHAUSTED")
	for _, o := range outcomes {
		if o == decide.Clarify {
			continue
		}
		if _, err := decisionFor(o).Escalated(r); !errors.Is(err, decide.ErrNotClarify) {
			t.Errorf("%s: error %v; want ErrNotClarify", o, err)
		}
	}
}
