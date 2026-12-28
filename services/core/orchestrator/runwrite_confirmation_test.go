package orchestrator_test

// STM-01, INV-25, INV-17, AGENT-08 (case 8, BEN-AUTH-0953): the Record holds an ACCEPT, so the investigation that waits for it takes AWAITING_CONFIRMATION to EVALUATING and Trust
// decides again on a fresh evidence snapshot. Every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func awaiting() orchestrator.Investigation {
	return orchestrator.Investigation{ID: turn.InvestigationID, State: "AWAITING_CONFIRMATION", Version: 4}
}

func TestAnAnsweredConfirmationTakesAFreshEvaluationAndWalksTheWritePath(t *testing.T) {
	w := newWfakes()
	res, err := newWrite(t, w).ContinueAfterConfirmation(context.Background(), sess, turn, awaiting(), "int_AA11@1")
	if err != nil {
		t.Fatal(err)
	}
	want := []orchestrator.State{"EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}
	if !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "COMPLETED" {
		t.Fatalf("states %v, final %s; want %v and COMPLETED", states(w.changes), res.Investigation.State, want)
	}
	if !reflect.DeepEqual(w.intents, []string{"int_AA11@1"}) || len(w.snapshots) != 1 || w.nDecide != 1 || w.nExec != 1 {
		t.Fatalf("evidence reads %v, snapshots %v, decisions %d, executes %d; want one fresh read of the request's intent, one decision, one execute", w.intents, w.snapshots, w.nDecide, w.nExec)
	}
	if w.session != sess {
		t.Fatalf("Trust was called with %+v, want the requester's recorded session %+v (INV-12)", w.session, sess)
	}
}

func TestAnInvestigationNotWaitingForAConfirmationIsNeverContinued(t *testing.T) {
	for _, state := range []orchestrator.State{"EVALUATING", "PLANNED", "EXECUTING", "COMPLETED", "REJECTED", "AWAITING_CLARIFICATION"} {
		w := newWfakes()
		inv := awaiting()
		inv.State = state
		_, err := newWrite(t, w).ContinueAfterConfirmation(context.Background(), sess, turn, inv, "int_AA11@1")
		if !errors.Is(err, orchestrator.ErrNotResumable) {
			t.Errorf("state %s: error %v, want ErrNotResumable", state, err)
		}
		if len(w.changes) != 0 || w.nDecide != 0 || w.nExec != 0 {
			t.Errorf("state %s: %d moves, %d decisions, %d executes; want none (a second call for one answer does nothing)", state, len(w.changes), w.nDecide, w.nExec)
		}
	}
}

func TestAContinuationOfAnotherInvestigationOrWithoutAnIntentIsRefused(t *testing.T) {
	w := newWfakes()
	other := awaiting()
	other.ID = "inv_OTHER1"
	if _, err := newWrite(t, w).ContinueAfterConfirmation(context.Background(), sess, turn, other, "int_AA11@1"); !errors.Is(err, orchestrator.ErrBadTurn) {
		t.Errorf("another investigation: %v, want ErrBadTurn", err)
	}
	if _, err := newWrite(t, w).ContinueAfterConfirmation(context.Background(), sess, turn, awaiting(), ""); !errors.Is(err, orchestrator.ErrBadTurn) {
		t.Errorf("no intent: %v, want ErrBadTurn", err)
	}
	if len(w.changes) != 0 || w.nDecide != 0 {
		t.Errorf("%d moves, %d decisions; want none", len(w.changes), w.nDecide)
	}
}
