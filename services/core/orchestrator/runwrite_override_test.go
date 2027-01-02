package orchestrator_test

// UI-08, O9, R22 (the Architect's ruling of 2 Jan 2027; REQ-STM-001, REQ-TRU-017; INV-01, INV-03, INV-17; AGENT-08): an operator's recorded override takes an investigation that Trust could not decide
// (BLOCKED_UNKNOWN, and only that state) to EVALUATING, and Trust decides again on a fresh evidence snapshot: the override releases nothing by itself, and a grant, if Trust issues one, is a new grant of the new
// decision. WAITING and ESCALATING are excluded. Every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func blocked() orchestrator.Investigation {
	return orchestrator.Investigation{ID: turn.InvestigationID, State: "BLOCKED_UNKNOWN", Version: 4}
}

func TestAnOverrideTakesABlockedInvestigationToAFreshEvaluationAndNeverPastTrust(t *testing.T) {
	w := newWfakes()
	res, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, blocked(), "int_AA11@1", orchestrator.OverridePrior{ExecutionState: "NOT_SENT"})
	if err != nil {
		t.Fatal(err)
	}
	want := []orchestrator.State{"EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}
	if !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "COMPLETED" {
		t.Fatalf("states %v, final %s; want %v and COMPLETED", states(w.changes), res.Investigation.State, want)
	}
	if !reflect.DeepEqual(w.intents, []string{"int_AA11@1"}) || len(w.snapshots) != 1 || w.nDecide != 1 {
		t.Fatalf("evidence reads %v, snapshots %v, decisions %d; want one fresh read of the intent and one decision by Trust", w.intents, w.snapshots, w.nDecide)
	}
	if w.session != sess {
		t.Fatalf("Trust was called with %+v, want the requester's recorded session %+v (INV-12)", w.session, sess)
	}
}

// R22: the edge is from BLOCKED_UNKNOWN alone. A wait, an escalation and every other state refuse it and nothing moves.
func TestAnOverrideOfAnyOtherStateMovesAndDecidesNothing(t *testing.T) {
	for _, state := range []orchestrator.State{"WAITING", "ESCALATING", "EVALUATING", "PLANNED", "EXECUTING", "RECOVERING", "COMPLETED", "REJECTED", "AWAITING_CONFIRMATION", "EXPLAINING"} {
		w := newWfakes()
		inv := blocked()
		inv.State = state
		_, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, inv, "int_AA11@1", orchestrator.OverridePrior{ExecutionState: "NOT_SENT"})
		if !errors.Is(err, orchestrator.ErrNotResumable) {
			t.Errorf("state %s: error %v, want ErrNotResumable", state, err)
		}
		if len(w.changes) != 0 || w.nDecide != 0 || w.nExec != 0 {
			t.Errorf("state %s: %d moves, %d decisions, %d executes; want none", state, len(w.changes), w.nDecide, w.nExec)
		}
	}
}

func TestAnOverrideOfAnotherInvestigationOrWithoutAnIntentIsRefused(t *testing.T) {
	w := newWfakes()
	other := blocked()
	other.ID = "inv_OTHER1"
	if _, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, other, "int_AA11@1", orchestrator.OverridePrior{ExecutionState: "NOT_SENT"}); !errors.Is(err, orchestrator.ErrBadTurn) {
		t.Errorf("another investigation: %v, want ErrBadTurn", err)
	}
	if _, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, blocked(), "", orchestrator.OverridePrior{ExecutionState: "NOT_SENT"}); !errors.Is(err, orchestrator.ErrBadTurn) {
		t.Errorf("no intent: %v, want ErrBadTurn", err)
	}
	if len(w.changes) != 0 || w.nDecide != 0 {
		t.Errorf("%d moves, %d decisions; want none", len(w.changes), w.nDecide)
	}
}

// The same door as every continuation (A161): only on the investigation's own recorded receipt.
func TestAnOverrideNeedsTheInvestigationsOwnRecordedInput(t *testing.T) {
	w := newWfakes()
	w.admission.TenantID = "ten_bb"
	if _, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, blocked(), "int_AA11@1", orchestrator.OverridePrior{ExecutionState: "NOT_SENT"}); !errors.Is(err, orchestrator.ErrNoInputReceived) {
		t.Fatalf("error %v, want ErrNoInputReceived", err)
	}
	if len(w.changes) != 0 || w.nDecide != 0 {
		t.Fatalf("%d moves, %d decisions; want none", len(w.changes), w.nDecide)
	}
}

// The table (PERD §28.2 as R22 adopts it): BLOCKED_UNKNOWN may go to EVALUATING; an escalation or a wait may not do so on an override.
func TestTheTableHasTheOverrideEdgeFromBlockedUnknownAlone(t *testing.T) {
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	has := func(from, to orchestrator.State) bool {
		for _, s := range tab.Exits(from) {
			if s == to {
				return true
			}
		}
		return false
	}
	if !has("BLOCKED_UNKNOWN", "EVALUATING") {
		t.Error("BLOCKED_UNKNOWN has no edge to EVALUATING")
	}
	if has("ESCALATING", "EVALUATING") {
		t.Error("ESCALATING has an edge to EVALUATING: R22 excludes it")
	}
}

// R33 (the Architect's ruling of 2 Jan 2027; INV-07, AGENT-08; SR2 on noema#2141): the run is holdOnly unless the hold's execution state on the Record PROVES that nothing was sent (NOT_COMMITTED or NOT_SENT).
// An UNKNOWN write verdict (SENT_RESULT_UNKNOWN), an empty state and a state nobody defined all default to holdOnly: a fresh ALLOW is never handed to the Executor, the run ends with ErrOutcomeUnknown, nothing is
// dispatched a second time and the unknown outcome stays for a person. A second write needs a verified "not applied" result and a new grant, which is another path and not this one.
func TestAnOverrideDefaultsToHoldOnlyUnlessTheRecordProvesNothingWasSent(t *testing.T) {
	for _, state := range []string{"SENT_RESULT_UNKNOWN", "", "SOMETHING_NEW", "sent_result_unknown"} {
		w := newWfakes()
		res, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, blocked(), "int_AA11@1", orchestrator.OverridePrior{ExecutionState: state, LastGrant: "gr_prior1"})
		if !errors.Is(err, orchestrator.ErrOutcomeUnknown) {
			t.Fatalf("state %q: error %v, want ErrOutcomeUnknown", state, err)
		}
		if w.nExec != 0 || w.nDecide != 1 || res.Investigation.State != "EVALUATING" {
			t.Fatalf("state %q: executes %d, decisions %d, final %s; want 0 executes, one fresh decision, EVALUATING", state, w.nExec, w.nDecide, res.Investigation.State)
		}
	}
	for _, state := range []string{"NOT_COMMITTED", "NOT_SENT"} { // proven unsent: the ordinary path
		w := newWfakes()
		if _, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, blocked(), "int_AA11@1", orchestrator.OverridePrior{ExecutionState: state}); err != nil || w.nExec != 1 {
			t.Errorf("state %s: err %v, executes %d; want the ordinary path", state, err, w.nExec)
		}
	}
}

// After an unknown write the caller must say which grant the write was made under: the run counts its dispatches from the Record by that grant's key, so without it nothing moves.
func TestAnOverrideAfterAnUnknownWriteNeedsTheGrantTheWriteWasMadeUnder(t *testing.T) {
	w := newWfakes()
	if _, err := newWrite(t, w).ContinueAfterOverride(context.Background(), sess, turn, blocked(), "int_AA11@1", orchestrator.OverridePrior{ExecutionState: "SENT_RESULT_UNKNOWN"}); !errors.Is(err, orchestrator.ErrBadTurn) {
		t.Fatalf("error %v, want ErrBadTurn", err)
	}
	if len(w.changes) != 0 || w.nDecide != 0 || w.nExec != 0 {
		t.Fatalf("%d moves, %d decisions, %d executes; want none", len(w.changes), w.nDecide, w.nExec)
	}
}
