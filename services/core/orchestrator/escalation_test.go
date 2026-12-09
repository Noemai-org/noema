package orchestrator_test

// A827 (interim, relayed; REQ-TRU-010, REQ-RCV-003; INV-12, INV-30): the Escalation port. It starts the escalation workflow only after the move to ESCALATING is on the Record, and only
// when the Trust result's DecisionID names the disposition of the run's own intent (A730, A761). All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

type escPort struct {
	reqs    []orchestrator.EscalationRequest
	session orchestrator.Session
	err     error
	seen    func() int // how many changes the Record held when Start was called
	atStart int
}

func (e *escPort) Start(_ context.Context, s orchestrator.Session, r orchestrator.EscalationRequest) error {
	e.reqs = append(e.reqs, r)
	e.session = s
	if e.seen != nil {
		e.atStart = e.seen()
	}
	return e.err
}

// queuePort plays the pack's priority routing (A891): the queue a decision's escalation case goes to. It records what it was asked.
type queuePort struct {
	queue string
	err   error
	asked []string
	by    orchestrator.Session
}

const testQueue = "SYNTH_ESCALATION_OPS"

func (q *queuePort) QueueFor(_ context.Context, s orchestrator.Session, decisionID string) (string, error) {
	q.asked, q.by = append(q.asked, decisionID), s
	return q.queue, q.err
}

func escalating(id, intent string) *fakes {
	f := happy()
	f.decision = orchestrator.Decision{ID: id, Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: intent}
	return f
}

func runnerWith(t *testing.T, f *fakes, e orchestrator.Escalation) *orchestrator.Runner {
	t.Helper()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: f, Evidence: f, Trust: f, Explainer: f, Recorder: f, Admissions: f})
	if err != nil {
		t.Fatal(err)
	}
	if e == nil {
		return r.WithEscalation(e)
	}
	return r.WithEscalation(e).WithEscalationQueues(&queuePort{queue: testQueue})
}

func TestAnEscalateThatNamesTheRunsOwnIntentStartsTheEscalationAfterEscalatingIsRecorded(t *testing.T) {
	f := escalating("dec_ZZ99", "int_AA11")
	e := &escPort{seen: func() int { return len(f.changes) }}
	res, err := runnerWith(t, f, e).RunRead(context.Background(), sess, turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("err %v state %s; want ESCALATING", err, res.Investigation.State)
	}
	if len(e.reqs) != 1 || e.reqs[0] != (orchestrator.EscalationRequest{InvestigationID: turn.InvestigationID, DispositionDecisionID: "dec_ZZ99", IntentRef: "int_AA11", Queue: testQueue}) {
		t.Fatalf("starts %+v; want one, for the investigation, the decision, the intent and the pack's queue", e.reqs)
	}
	if e.session != sess {
		t.Errorf("session %+v; want the verified session (INV-12)", e.session)
	}
	if e.atStart != len(f.changes) || res.Investigation.State != states(f.changes)[len(f.changes)-1] {
		t.Errorf("Start saw %d recorded changes of %d; want all of them, the move to ESCALATING included (the Record comes first)", e.atStart, len(f.changes))
	}
}

func TestAnEscalateThatDoesNotNameTheRunsOwnIntentStartsNothing(t *testing.T) {
	for name, d := range map[string]orchestrator.Decision{
		"another intent":             {ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_OTHER"},
		"no intent named":            {ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE},
		"no decision id":             {Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"},
		"a decision id with a space": {ID: "dec ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"},
	} {
		f := happy()
		f.decision = d
		e := &escPort{}
		res, err := runnerWith(t, f, e).RunRead(context.Background(), sess, turn)
		if !errors.Is(err, orchestrator.ErrEscalationNotOwn) || len(e.reqs) != 0 {
			t.Errorf("%s: err %v, starts %d; want ErrEscalationNotOwn and nothing started", name, err, len(e.reqs))
		}
		if res.Investigation.State != "ESCALATING" {
			t.Errorf("%s: state %s; the run still ends where the table puts it", name, res.Investigation.State)
		}
	}
}

func TestOnlyAnEscalateStartsAnEscalationAndAFailedStartIsReported(t *testing.T) {
	for _, o := range []contracts.EnumsV1DecisionOutcome{contracts.EnumsV1DecisionOutcomeREJECT, contracts.EnumsV1DecisionOutcomeCLARIFY, contracts.EnumsV1DecisionOutcomeCONFIRM,
		contracts.EnumsV1DecisionOutcomeWAIT, contracts.EnumsV1DecisionOutcomeUNKNOWN} {
		f := happy()
		f.decision = orchestrator.Decision{ID: "dec_ZZ99", Outcome: o, IntentRef: "int_AA11"}
		e := &escPort{}
		if _, err := runnerWith(t, f, e).RunRead(context.Background(), sess, turn); err != nil || len(e.reqs) != 0 {
			t.Errorf("%s: err %v, starts %d; want none", o, err, len(e.reqs))
		}
	}
	boom := errors.New("synthetic")
	f := escalating("dec_ZZ99", "int_AA11")
	res, err := runnerWith(t, f, &escPort{err: boom}).RunRead(context.Background(), sess, turn)
	if !errors.Is(err, boom) || res.Investigation.State != "ESCALATING" {
		t.Errorf("err %v state %s; want the start's error and the recorded ESCALATING", err, res.Investigation.State)
	}
}

func TestARunWithNoEscalationPortEndsInEscalatingAsBefore(t *testing.T) {
	f := escalating("dec_ZZ99", "int_AA11")
	if res, err := runnerWith(t, f, nil).RunRead(context.Background(), sess, turn); err != nil || res.Investigation.State != "ESCALATING" {
		t.Errorf("err %v state %s; want ESCALATING and no error", err, res.Investigation.State)
	}
}
