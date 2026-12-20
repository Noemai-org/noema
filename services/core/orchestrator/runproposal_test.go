package orchestrator_test

// BEN-39 P6b (A1490 D5, D6; REQ-TRU-011; A161; INV-12, EC-E16; SYNTHETIC): a proposal intent the gate admitted runs the same write path as a Mode 1 turn,
// admitted on the Record's PROPOSAL_RECEIVED instead of INPUT_RECEIVED. The interpretation is the deterministic builder's, already done: the runner asks no
// Interpreter and no model.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

var pturn = orchestrator.ProposalTurn{InvestigationID: "inv_AA11", CorrelationID: "corr_AA11", ProposalReceivedRef: "recev_AA11",
	RequestID: "3f2b8c1e-5d4a-4b7e-9a10-2c6d8e0f1a23", IntentRef: "int_AA11@1"}

func proposalFakes() *wfakes {
	w := newWfakes()
	w.admission.EventType = "PROPOSAL_RECEIVED"
	return w
}

func TestAnAdmittedProposalRunsTheWritePathWithNoInterpreter(t *testing.T) {
	w := proposalFakes()
	res, err := newWrite(t, w).RunProposal(context.Background(), sess, pturn)
	if err != nil {
		t.Fatal(err)
	}
	want := []orchestrator.State{"INTERPRETING", "EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}
	if !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "COMPLETED" {
		t.Fatalf("states %v, final %+v; want %v", states(w.changes), res.Investigation, want)
	}
	if count(w.calls, "interpret") != 0 {
		t.Fatal("a proposal was sent to the Interpreter")
	}
	if w.lookedUp != "recev_AA11" || len(w.intents) != 1 || w.intents[0] != "int_AA11@1" {
		t.Fatalf("looked up %q, evidence for %v", w.lookedUp, w.intents)
	}
}

// A161 for a proposal: the runner starts only on the Record's PROPOSAL_RECEIVED of this tenant, principal, correlation and request. Nothing is recorded or
// decided otherwise.
func TestAProposalRunNeedsItsRecordedReceipt(t *testing.T) {
	for name, mutate := range map[string]func(w *wfakes, p *orchestrator.ProposalTurn, s *orchestrator.Session){
		"an INPUT_RECEIVED": func(w *wfakes, _ *orchestrator.ProposalTurn, _ *orchestrator.Session) {
			w.admission.EventType = "INPUT_RECEIVED"
		},
		"another tenant": func(w *wfakes, _ *orchestrator.ProposalTurn, _ *orchestrator.Session) {
			w.admission.TenantID = "ten_bb"
		},
		"another principal": func(w *wfakes, _ *orchestrator.ProposalTurn, _ *orchestrator.Session) {
			w.admission.PrincipalID = "usr_02"
		},
		"another correlation": func(w *wfakes, _ *orchestrator.ProposalTurn, _ *orchestrator.Session) {
			w.admission.CorrelationID = "corr_BB22"
		},
		"another request": func(w *wfakes, _ *orchestrator.ProposalTurn, _ *orchestrator.Session) {
			w.admission.RequestID = "4f2b8c1e-5d4a-4b7e-9a10-2c6d8e0f1a23"
		},
		"no such event": func(w *wfakes, _ *orchestrator.ProposalTurn, _ *orchestrator.Session) {
			w.admitEr = errors.New("SYNTHETIC: not found")
		},
		"no reference": func(_ *wfakes, p *orchestrator.ProposalTurn, _ *orchestrator.Session) { p.ProposalReceivedRef = "" },
		"a reference off pattern": func(_ *wfakes, p *orchestrator.ProposalTurn, _ *orchestrator.Session) {
			p.ProposalReceivedRef = "evt_AA11"
		},
		"an intent off pattern":  func(_ *wfakes, p *orchestrator.ProposalTurn, _ *orchestrator.Session) { p.IntentRef = "int_AA11" },
		"a later intent version": func(_ *wfakes, p *orchestrator.ProposalTurn, _ *orchestrator.Session) { p.IntentRef = "int_AA11@2" },
		"a request off pattern":  func(_ *wfakes, p *orchestrator.ProposalTurn, _ *orchestrator.Session) { p.RequestID = "x" },
		"no investigation":       func(_ *wfakes, p *orchestrator.ProposalTurn, _ *orchestrator.Session) { p.InvestigationID = "" },
		"no session":             func(_ *wfakes, _ *orchestrator.ProposalTurn, s *orchestrator.Session) { s.PrincipalID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			w := proposalFakes()
			p, s := pturn, sess
			mutate(w, &p, &s)
			if _, err := newWrite(t, w).RunProposal(context.Background(), s, p); err == nil {
				t.Fatal("the run started")
			}
			if len(w.changes) != 0 || count(w.calls, "decide") != 0 {
				t.Fatalf("recorded %v, called %v", w.changes, w.calls)
			}
		})
	}
}

// EC-E16: a move the Record cannot take stops the run before Trust is asked.
func TestAProposalRunStopsWhenTheRecordCannotTakeAMove(t *testing.T) {
	w := proposalFakes()
	w.failAt = 2
	if _, err := newWrite(t, w).RunProposal(context.Background(), sess, pturn); err == nil || count(w.calls, "decide") != 0 {
		t.Fatalf("%v, %v", err, w.calls)
	}
}
