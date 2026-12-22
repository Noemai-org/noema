package orchestrator_test

// BEN-39 P6b (A1490 D5, D6; REQ-TRU-011; A161; INV-12, EC-E16; SYNTHETIC): a proposal intent the gate admitted runs the same write path as a Mode 1 turn,
// admitted on the Record's PROPOSAL_RECEIVED instead of INPUT_RECEIVED. The interpretation is the deterministic builder's, already done: the runner asks no
// Interpreter and no model.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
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

// BEN-39 P6b item 7 (A1679: a stuck RECEIVED must resolve; A161; INV-01, INV-03, AGENT-08): a proposal run that stopped before Trust decided (a full queue, a
// failed port or a restart after the investigation was made) is resumed from the state its investigation stopped in, on the same receipt checks. The
// interpretation was the deterministic builder's, so nothing is asked of an Interpreter; a state past EVALUATING is never resumed here.
func TestAStuckProposalResumesFromTheStateItsInvestigationStoppedIn(t *testing.T) {
	for name, c := range map[string]struct {
		inv  orchestrator.Investigation
		want []orchestrator.State
	}{
		"never moved":          {orchestrator.Investigation{ID: "inv_AA11", State: "RECEIVED"}, []orchestrator.State{"INTERPRETING", "EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}},
		"stopped interpreting": {orchestrator.Investigation{ID: "inv_AA11", State: "INTERPRETING", Version: 1}, []orchestrator.State{"EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}},
		"stopped evaluating":   {orchestrator.Investigation{ID: "inv_AA11", State: "EVALUATING", Version: 2}, []orchestrator.State{"PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := proposalFakes()
			res, err := newWrite(t, w).ResumeProposal(context.Background(), sess, pturn, c.inv, nil)
			if err != nil || !reflect.DeepEqual(states(w.changes), c.want) || res.Investigation.State != "COMPLETED" {
				t.Fatalf("%v: states %v, final %+v; want %v", err, states(w.changes), res.Investigation, c.want)
			}
			if count(w.calls, "interpret") != 0 || w.nDecide != 1 || w.lookedUp != "recev_AA11" {
				t.Fatalf("interpret %d, decide %d, looked up %q", count(w.calls, "interpret"), w.nDecide, w.lookedUp)
			}
		})
	}
}

func TestAProposalIsNotResumedPastEvaluatingOrWithoutItsReceipt(t *testing.T) {
	for name, c := range map[string]struct {
		inv    orchestrator.Investigation
		mutate func(*wfakes)
		want   error
	}{
		"planned":               {orchestrator.Investigation{ID: "inv_AA11", State: "PLANNED", Version: 3}, nil, orchestrator.ErrNotResumable},
		"awaiting confirmation": {orchestrator.Investigation{ID: "inv_AA11", State: "AWAITING_CONFIRMATION", Version: 3}, nil, orchestrator.ErrNotResumable},
		"another investigation": {orchestrator.Investigation{ID: "inv_BB22", State: "EVALUATING", Version: 2}, nil, orchestrator.ErrBadTurn},
		"an INPUT_RECEIVED": {orchestrator.Investigation{ID: "inv_AA11", State: "EVALUATING", Version: 2}, func(w *wfakes) {
			w.admission.EventType = "INPUT_RECEIVED"
		}, orchestrator.ErrNoInputReceived},
	} {
		t.Run(name, func(t *testing.T) {
			w := proposalFakes()
			if c.mutate != nil {
				c.mutate(w)
			}
			if _, err := newWrite(t, w).ResumeProposal(context.Background(), sess, pturn, c.inv, nil); !errors.Is(err, c.want) {
				t.Fatalf("%v; want %v", err, c.want)
			}
			if len(w.changes) != 0 || w.nDecide != 0 {
				t.Fatalf("recorded %v, decided %d", w.changes, w.nDecide)
			}
		})
	}
}

// A1727: a proposal's run calls its decided hook once, right after Trust's decision is recorded and before the write path goes on (so the caller's run hold
// ends there and no pooled connection is held for the whole run). With no hook the run is as before.
func TestAProposalRunCallsItsDecidedHookOnceRightAfterTheDecision(t *testing.T) {
	w := proposalFakes()
	var at []string
	n := 0
	_, err := newWrite(t, w).ResumeProposal(context.Background(), sess, pturn, orchestrator.Investigation{ID: pturn.InvestigationID, State: "RECEIVED"}, func() {
		n++
		at = append([]string(nil), w.calls...)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("the decided hook was called %d times; want once (A1727)", n)
	}
	if len(at) == 0 || at[len(at)-1] != "decide" {
		t.Fatalf("the decided hook was called after %v; want right after decide (A1727)", at)
	}
	if count(w.calls, "decide") != 1 || len(w.calls) <= len(at) {
		t.Fatalf("calls %v, hook after %v: the write path must go on after the hook", w.calls, at)
	}
}

// A1771 on noema#1589 (A1727): the run hold is released only once Trust's decision has been committed to the Record. Trust records some outcomes with no
// decision ID (UNKNOWN, a REJECT before T13, a CLARIFY with no facts: nothing is on the Record); for those the hook is not called, and the hold ends with the
// run, as before A1727. A recorded decision (its ID set) calls it once.
func TestAProposalRunReleasesItsHoldOnlyOnARecordedDecision(t *testing.T) {
	for _, tc := range []struct {
		name string
		d    orchestrator.Decision
		want int
	}{
		{"UNKNOWN, not recorded", orchestrator.Decision{Outcome: contracts.EnumsV1DecisionOutcomeUNKNOWN}, 0},
		{"REJECT before T13, not recorded", orchestrator.Decision{Outcome: contracts.EnumsV1DecisionOutcomeREJECT}, 0},
		{"REJECT, recorded", orchestrator.Decision{ID: "dec_SYNTH01", Outcome: contracts.EnumsV1DecisionOutcomeREJECT}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := proposalFakes()
			w.decisions = []orchestrator.Decision{tc.d}
			n := 0
			_, _ = newWrite(t, w).ResumeProposal(context.Background(), sess, pturn, orchestrator.Investigation{ID: pturn.InvestigationID, State: "RECEIVED"}, func() { n++ })
			if count(w.calls, "decide") != 1 || n != tc.want {
				t.Fatalf("decided %d times, hook called %d times; want 1 and %d (the hold ends only on a recorded decision)", count(w.calls, "decide"), n, tc.want)
			}
		})
	}
}
