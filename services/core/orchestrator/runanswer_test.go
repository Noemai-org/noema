package orchestrator_test

// AMB-05 (REQ-AMB-006, US-11, EC-T06; STM-01, INV-12, INV-17): an answer takes its investigation to a fresh evaluation, as the session that answered. Every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func answered(state orchestrator.State) orchestrator.Investigation {
	return orchestrator.Investigation{ID: turn.InvestigationID, State: state, Version: 7}
}

func TestAnAnswerTakesAFreshEvaluationFromEachStateItCanFind(t *testing.T) {
	path := []orchestrator.State{"PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}
	for state, first := range map[orchestrator.State][]orchestrator.State{"AWAITING_CLARIFICATION": {"INTERPRETING", "EVALUATING"}, "INTERPRETING": {"EVALUATING"}, "EVALUATING": nil} {
		w := newWfakes()
		later := sess
		later.AuthnRef = "ses_later"
		res, err := newWrite(t, w).ContinueAfterAnswer(context.Background(), later, turn, answered(state), "int_AA11@2")
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		if want := append(append([]orchestrator.State{}, first...), path...); !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "COMPLETED" {
			t.Errorf("%s: states %v; want %v", state, states(w.changes), want)
		}
		if !reflect.DeepEqual(w.intents, []string{"int_AA11@2"}) || w.nDecide != 1 || w.nExec != 1 || w.session != later {
			t.Errorf("%s: evidence %v, %d decisions, %d executes, session %+v; want one fresh read of the saved version as the session that answered", state, w.intents, w.nDecide, w.nExec, w.session)
		}
	}
}

func TestAnAnswerThatLeadsToAnotherQuestionWaitsAgain(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{{ID: "dec_AA12", Outcome: contracts.EnumsV1DecisionOutcomeCLARIFY}}
	res, err := newWrite(t, w).ContinueAfterAnswer(context.Background(), sess, turn, answered("AWAITING_CLARIFICATION"), "int_AA11@1")
	if err != nil || res.Investigation.State != "AWAITING_CLARIFICATION" || res.Investigation.Version != 10 || w.nExec != 0 {
		t.Fatalf("%+v, %v; want the investigation waiting again after three moves", res.Investigation, err)
	}
}

func TestAnAnswerMovesNoInvestigationThatDoesNotWaitForIt(t *testing.T) {
	for _, state := range []orchestrator.State{"RECEIVED", "DORMANT", "EXPIRED", "AWAITING_CONFIRMATION", "PLANNED", "EXECUTING", "RECOVERING", "COMPLETED", "ESCALATED"} {
		w := newWfakes()
		if _, err := newWrite(t, w).ContinueAfterAnswer(context.Background(), sess, turn, answered(state), "int_AA11@2"); !errors.Is(err, orchestrator.ErrNotResumable) {
			t.Errorf("%s: %v; want ErrNotResumable", state, err)
		}
		if len(w.changes) != 0 || len(w.intents) != 0 || w.nDecide != 0 {
			t.Errorf("%s: %d moves, %d reads, %d decisions; want none", state, len(w.changes), len(w.intents), w.nDecide)
		}
	}
}

func TestAnAnswerOfAnotherPersonInvestigationOrIntentIsRefused(t *testing.T) {
	other, elsewhere := sess, answered("AWAITING_CLARIFICATION")
	other.PrincipalID, elsewhere.ID = "usr_other", "inv_OTHER1"
	for name, c := range map[string]struct {
		s      orchestrator.Session
		inv    orchestrator.Investigation
		intent string
		want   error
	}{
		"another person":        {other, answered("AWAITING_CLARIFICATION"), "int_AA11@2", orchestrator.ErrNoInputReceived},
		"another investigation": {sess, elsewhere, "int_AA11@2", orchestrator.ErrBadTurn},
		"no intent":             {sess, answered("AWAITING_CLARIFICATION"), "", orchestrator.ErrBadTurn},
	} {
		w := newWfakes()
		if _, err := newWrite(t, w).ContinueAfterAnswer(context.Background(), c.s, turn, c.inv, c.intent); !errors.Is(err, c.want) {
			t.Errorf("%s: %v; want %v", name, err, c.want)
		}
		if len(w.changes) != 0 || w.nDecide != 0 {
			t.Errorf("%s: %d moves, %d decisions; want none", name, len(w.changes), w.nDecide)
		}
	}
}
