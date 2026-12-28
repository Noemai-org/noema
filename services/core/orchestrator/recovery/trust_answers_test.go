package recovery_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/recovery"
)

const secondGrant = "grt_BB22"

// answers is Trust during a recovery: it gives one scripted answer and counts how often it was asked.
type answers struct {
	d     orchestrator.Decision
	err   error
	asked int
}

func (a *answers) Decide(context.Context, orchestrator.Session, string, orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	a.asked++
	return a.d, a.err
}

// startedEscalations is the start of a handoff's workflow and the queue port the runner needs for it: it counts the starts.
type startedEscalations struct{ n int }

func (s *startedEscalations) Start(context.Context, orchestrator.Session, orchestrator.EscalationRequest) error {
	s.n++
	return nil
}

func (s *startedEscalations) QueueFor(context.Context, orchestrator.Session, string) (string, error) {
	return "SYNTHETIC", nil
}

// asked counts how often the Executor of the recovery is asked to spend, and refuses as the one of production does. Not being asked is the rule; the refusal is only the last guard behind it.
type asked struct{ n int }

func (a *asked) Execute(ctx context.Context, s orchestrator.Session, g string) (orchestrator.Receipt, error) {
	a.n++
	return recovery.NoDispatch{}.Execute(ctx, s, g)
}

// recovering is a recovery pass over w whose Trust answers as scripted.
func (w *world) recovering(t *testing.T, trust orchestrator.Trust, x orchestrator.Executor, esc *startedEscalations) *recovery.Activity {
	t.Helper()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab},
		orchestrator.Ports{Interpreter: w, Evidence: w, Trust: trust, Explainer: w, Recorder: w, Admissions: w},
		orchestrator.WritePorts{Executor: x, Verifier: w, Journal: w, Bindings: w}, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	r.WithEscalation(esc).WithEscalationQueues(esc)
	a, err := recovery.New(recovery.Config{IdleMS: 60000, Batch: 10, RunTimeoutMS: 30000}, w, w, w, w, r)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func answer(o contracts.EnumsV1DecisionOutcome) orchestrator.Decision {
	return orchestrator.Decision{ID: "dec_BB22", Outcome: o, IntentRef: intentRef}
}

// STM-05 (A1953; REQ-RCV-001, REQ-STM-001, REQ-STM-002; INV-03, INV-07, AGENT-08): on recovery Trust may be asked again, and whatever it answers nothing is dispatched. A handoff (ESCALATE) or
// a hold (WAIT, UNKNOWN) is taken; every other answer, a new ALLOW included, stops for a person with the investigation left in EVALUATING and the new grant never given to the Executor. It holds
// from each state a pass takes up: a stop after the spend, before or after the verdict was asked for, and a stop between the verdict and the next decision.
func TestRecoverTakesOnlyAHandoffOrAHoldFromEachAnswerOfTrust(t *testing.T) {
	allow, read := answer(contracts.EnumsV1DecisionOutcomeALLOW), answer(contracts.EnumsV1DecisionOutcomeALLOW)
	allow.GrantIDs, read.Read = []string{secondGrant}, true
	for _, tc := range []struct {
		name    string
		trust   answers
		want    recovery.Outcome
		state   orchestrator.State
		handoff int
	}{
		{"ALLOW with a new grant", answers{d: allow}, recovery.NeedsPerson, "EVALUATING", 0},
		{"ALLOW of a read", answers{d: read}, recovery.NeedsPerson, "EVALUATING", 0},
		{"CONFIRM", answers{d: answer(contracts.EnumsV1DecisionOutcomeCONFIRM)}, recovery.NeedsPerson, "EVALUATING", 0},
		{"CLARIFY", answers{d: answer(contracts.EnumsV1DecisionOutcomeCLARIFY)}, recovery.NeedsPerson, "EVALUATING", 0},
		{"REJECT", answers{d: answer(contracts.EnumsV1DecisionOutcomeREJECT)}, recovery.NeedsPerson, "EVALUATING", 0},
		{"an answer outside the contract", answers{d: answer("PROCEED")}, recovery.NeedsPerson, "EVALUATING", 0},
		{"no answer", answers{err: errors.New("synthetic: Trust is unavailable")}, recovery.Failed, "EVALUATING", 0},
		{"WAIT", answers{d: answer(contracts.EnumsV1DecisionOutcomeWAIT)}, recovery.Resumed, "WAITING", 0},
		{"UNKNOWN", answers{d: answer(contracts.EnumsV1DecisionOutcomeUNKNOWN)}, recovery.Resumed, "BLOCKED_UNKNOWN", 0},
		// a handoff is attempted and the investigation is ESCALATING: recovery never says ESCALATED, which only a verified handoff may (A1852)
		{"ESCALATE", answers{d: answer(contracts.EnumsV1DecisionOutcomeESCALATE)}, recovery.Resumed, "ESCALATING", 1},
	} {
		for _, from := range []orchestrator.State{"PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "RECOVERING", "EVALUATING"} {
			t.Run(tc.name+" from "+string(from), func(t *testing.T) {
				w, trust, exec, esc := newWorld(), tc.trust, &asked{}, &startedEscalations{}
				w.spent[grantID], w.verdicts = true, []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
				w.rows[invID].inv = orchestrator.Investigation{ID: invID, State: from, Version: 4}
				w.rows[invID].decision = orchestrator.Decision{ID: decisionID, Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{grantID}, IntentRef: intentRef}
				rep, err := w.recovering(t, &trust, exec, esc).Recover(tctx(), tenantA)
				if err != nil {
					t.Fatal(err)
				}
				if exec.n != 0 {
					t.Fatalf("recovery asked the Executor to spend %d times, want 0", exec.n)
				}
				if got := outcomeOf(rep, invID); got != tc.want || w.state() != tc.state {
					t.Fatalf("outcome %q in state %s, want %q in %s", got, w.state(), tc.want, tc.state)
				}
				if trust.asked != 1 || esc.n != tc.handoff {
					t.Fatalf("Trust asked %d times and %d handoffs started, want 1 and %d", trust.asked, esc.n, tc.handoff)
				}
			})
		}
	}
}

// STM-05 (A1953; INV-03, AGENT-08): the runner itself never spends in a recovery. The pass's own check of an unspent grant is not the only thing that stands before the Executor.
func TestRecoverWriteOfAnUnspentGrantIsRefusedByTheRunnerItself(t *testing.T) {
	w := newWorld()
	w.rows[invID].inv = orchestrator.Investigation{ID: invID, State: "PLANNED", Version: 3}
	turn := orchestrator.Turn{InvestigationID: invID, CorrelationID: corrID, Text: "recovery", InputReceivedRef: recevID, RequestID: reqID}
	var r recovery.Resumer = w.runner(t, w)
	_, err := r.RecoverWrite(tctx(), orchestrator.Session{TenantID: tenantA, PrincipalID: principal, Role: "requester"}, turn, w.rows[invID].inv,
		orchestrator.Decision{ID: decisionID, Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{grantID}, IntentRef: intentRef})
	if d, e, v := w.counts(); !errors.Is(err, orchestrator.ErrNotResumable) || d != 0 || e != 0 || v != 0 || w.state() != "PLANNED" {
		t.Fatalf("err %v, decides %d, executes %d, verifies %d, state %s; want ErrNotResumable, 0, 0, 0, PLANNED", err, d, e, v, w.state())
	}
}
