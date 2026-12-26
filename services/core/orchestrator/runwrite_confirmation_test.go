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

// BEN-39 P6b, the Architect's rulings A1678 and A1684 (STM-01, INV-25, INV-17; A161 for Mode 2): an agent's proposal that waits for a MAKER_CHECKER confirmation was
// admitted on the Record's PROPOSAL_RECEIVED, not on an INPUT_RECEIVED. Once the Record holds an eligible approver's ACCEPT, its investigation continues from the stored
// state to a fresh evaluation, the grant and the execution, exactly as a Mode 1 turn does. Every identifier is SYNTHETIC.
func TestAnAnsweredConfirmationOfAProposalContinuesToTheGrantAndTheExecution(t *testing.T) {
	w := proposalFakes()
	ct := turn
	ct.Text = "confirmation"
	res, err := newWrite(t, w).ContinueAfterConfirmation(context.Background(), sess, ct, awaiting(), "int_AA11@1")
	if err != nil {
		t.Fatalf("the continuation of an accepted proposal failed: %v", err)
	}
	want := []orchestrator.State{"EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}
	if !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "COMPLETED" {
		t.Fatalf("states %v, final %s; want %v and COMPLETED", states(w.changes), res.Investigation.State, want)
	}
	if w.lookedUp != "recev_AA11" || w.nDecide != 1 || w.nExec != 1 || count(w.calls, "interpret") != 0 {
		t.Fatalf("looked up %q, %d decisions, %d executes, %d interpretations; want its PROPOSAL_RECEIVED, one decision, one execute, no Interpreter",
			w.lookedUp, w.nDecide, w.nExec, count(w.calls, "interpret"))
	}
	if w.session != sess {
		t.Fatalf("Trust was called with %+v, want the requester's recorded session %+v (INV-12)", w.session, sess)
	}
}

// A161 for both modes: a continuation runs only on its own recorded receipt, an INPUT_RECEIVED or a PROPOSAL_RECEIVED of this tenant, principal, correlation and request.
// Any other event, or a receipt of another tenant, principal, correlation or request, moves and decides nothing.
func TestAContinuationNeedsItsOwnRecordedInputOrProposal(t *testing.T) {
	for name, mutate := range map[string]func(w *wfakes){
		"another event type":  func(w *wfakes) { w.admission.EventType = "INTENT_ADMITTED" },
		"another tenant":      func(w *wfakes) { w.admission.TenantID = "ten_bb" },
		"another principal":   func(w *wfakes) { w.admission.PrincipalID = "usr_02" },
		"another correlation": func(w *wfakes) { w.admission.CorrelationID = "corr_BB22" },
		"another request":     func(w *wfakes) { w.admission.RequestID = "4f2b8c1e-5d4a-4b7e-9a10-2c6d8e0f1a23" },
		"no such event":       func(w *wfakes) { w.admitEr = errors.New("SYNTHETIC: not found") },
	} {
		for _, kind := range []string{"INPUT_RECEIVED", "PROPOSAL_RECEIVED"} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				w := newWfakes()
				w.admission.EventType = kind
				mutate(w)
				ct := turn
				ct.Text = "confirmation"
				if _, err := newWrite(t, w).ContinueAfterConfirmation(context.Background(), sess, ct, awaiting(), "int_AA11@1"); !errors.Is(err, orchestrator.ErrNoInputReceived) {
					t.Fatalf("error %v, want ErrNoInputReceived", err)
				}
				if len(w.changes) != 0 || w.nDecide != 0 || w.nExec != 0 {
					t.Fatalf("%d moves, %d decisions, %d executes; want none", len(w.changes), w.nDecide, w.nExec)
				}
			})
		}
	}
}

// A161, the doors kept apart (BEN-39 P6b): a Mode 1 run and a resume of a Mode 1 write start only on an INPUT_RECEIVED; an agent's PROPOSAL_RECEIVED opens
// only RunProposal and a continuation after an ACCEPT.
func TestAModeOneRunOrResumeNeverStartsOnAProposalReceived(t *testing.T) {
	w := proposalFakes()
	if _, err := newWrite(t, w).RunWrite(context.Background(), sess, turn); !errors.Is(err, orchestrator.ErrNoInputReceived) {
		t.Fatalf("RunWrite on a PROPOSAL_RECEIVED: %v, want ErrNoInputReceived", err)
	}
	d := orchestrator.Decision{ID: "dec_AA11", GrantIDs: []string{"grt_AA11"}, IntentRef: "int_AA11@1"}
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "PLANNED", Version: 3}
	if _, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, d); !errors.Is(err, orchestrator.ErrNoInputReceived) {
		t.Fatalf("ResumeWrite on a PROPOSAL_RECEIVED: %v, want ErrNoInputReceived", err)
	}
	if len(w.changes) != 0 || w.nDecide != 0 || w.nExec != 0 {
		t.Fatalf("%d moves, %d decisions, %d executes; want none", len(w.changes), w.nDecide, w.nExec)
	}
}
