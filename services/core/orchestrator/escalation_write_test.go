package orchestrator_test

// DEBT-66 (the Architect's order of 5 Dec 2026, A891; REQ-TRU-010, REQ-RCV-003, REQ-STM-001; INV-12, INV-30, AGENT-08; SYNTHETIC): the Escalation port of noema#1149 was tested only through
// RunRead. The write path takes the same arrow in `(*wrun).evaluate` (runwrite.go), the function RunWrite and, after a recovery, ResumeWrite reach, and no test drove an ESCALATE through it.
// The cases here are the read path's, run through the write path, and the A891 queue: the request carries a pack-declared queue, and nothing starts without one.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func escalatingWrite(decisions ...orchestrator.Decision) *wfakes {
	w := newWfakes()
	w.decisions = decisions
	return w
}

func writeRunnerWith(t *testing.T, w *wfakes, e orchestrator.Escalation, q orchestrator.EscalationQueues) *orchestrator.WriteRunner {
	t.Helper()
	r := newWrite(t, w)
	r.WithEscalation(e)
	if q != nil {
		r.WithEscalationQueues(q)
	}
	return r
}

var escalateOwn = orchestrator.Decision{ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"}

// DEBT-66: an ESCALATE reached through RunWrite starts the escalation once, with the pack's queue, only after the move to ESCALATING is on the Record.
func TestAnEscalateOnTheWritePathStartsTheEscalationAfterEscalatingIsRecorded(t *testing.T) {
	w := escalatingWrite(escalateOwn)
	e := &escPort{seen: func() int { return len(w.changes) }}
	q := &queuePort{queue: testQueue}
	res, err := writeRunnerWith(t, w, e, q).RunWrite(context.Background(), sess, turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("err %v state %s; want ESCALATING", err, res.Investigation.State)
	}
	if want := []orchestrator.EscalationRequest{{InvestigationID: turn.InvestigationID, DispositionDecisionID: "dec_ZZ99", IntentRef: "int_AA11", Queue: testQueue}}; !reflect.DeepEqual(e.reqs, want) {
		t.Fatalf("starts %+v; want %+v", e.reqs, want)
	}
	if e.session != sess || q.by != sess || !reflect.DeepEqual(q.asked, []string{"dec_ZZ99"}) {
		t.Errorf("start session %+v, queue session %+v, queue asked %v; want the verified session twice and the decision once (INV-12)", e.session, q.by, q.asked)
	}
	if e.atStart != len(w.changes) || w.nExec != 0 {
		t.Errorf("Start saw %d recorded changes of %d, executes %d; want all the changes, ESCALATING included, and no dispatch (the Record comes first)", e.atStart, len(w.changes), w.nExec)
	}
}

// DEBT-66: a decision that names another run's intent, or has no usable id, starts nothing on the write path either. A decision that names no intent keeps the evaluation's own (the
// rule of TestADecisionWithNoIntentKeepsTheIntentOfTheEvaluation), so it is this run's.
func TestAnEscalateOnTheWritePathThatIsNotTheRunsOwnStartsNothing(t *testing.T) {
	for name, d := range map[string]orchestrator.Decision{
		"another intent":             {ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_OTHER"},
		"no decision id":             {Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"},
		"a decision id with a space": {ID: "dec ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"},
	} {
		w := escalatingWrite(d)
		e := &escPort{}
		res, err := writeRunnerWith(t, w, e, &queuePort{queue: testQueue}).RunWrite(context.Background(), sess, turn)
		if !errors.Is(err, orchestrator.ErrEscalationNotOwn) || len(e.reqs) != 0 {
			t.Errorf("%s: err %v, starts %d; want ErrEscalationNotOwn and nothing started", name, err, len(e.reqs))
		}
		if res.Investigation.State != "ESCALATING" {
			t.Errorf("%s: state %s; the run still ends where the table puts it", name, res.Investigation.State)
		}
	}
	w := escalatingWrite(orchestrator.Decision{ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE})
	e := &escPort{}
	if _, err := writeRunnerWith(t, w, e, &queuePort{queue: testQueue}).RunWrite(context.Background(), sess, turn); err != nil || len(e.reqs) != 1 || e.reqs[0].IntentRef != "int_AA11" {
		t.Errorf("a decision with no intent: err %v, starts %+v; want one start on the run's own intent int_AA11", err, e.reqs)
	}
}

// DEBT-66: only an ESCALATE starts one; a failed start is reported and the recorded ESCALATING stays.
func TestOnTheWritePathOnlyAnEscalateStartsAndAFailedStartIsReported(t *testing.T) {
	for _, o := range []contracts.EnumsV1DecisionOutcome{contracts.EnumsV1DecisionOutcomeREJECT, contracts.EnumsV1DecisionOutcomeCLARIFY, contracts.EnumsV1DecisionOutcomeCONFIRM,
		contracts.EnumsV1DecisionOutcomeWAIT, contracts.EnumsV1DecisionOutcomeUNKNOWN} {
		w := escalatingWrite(orchestrator.Decision{ID: "dec_ZZ99", Outcome: o, IntentRef: "int_AA11"})
		e := &escPort{}
		q := &queuePort{queue: testQueue}
		if _, err := writeRunnerWith(t, w, e, q).RunWrite(context.Background(), sess, turn); err != nil || len(e.reqs) != 0 || len(q.asked) != 0 {
			t.Errorf("%s: err %v, starts %d, queue asked %d; want none", o, err, len(e.reqs), len(q.asked))
		}
	}
	boom := errors.New("synthetic")
	w := escalatingWrite(escalateOwn)
	res, err := writeRunnerWith(t, w, &escPort{err: boom}, &queuePort{queue: testQueue}).RunWrite(context.Background(), sess, turn)
	if !errors.Is(err, boom) || res.Investigation.State != "ESCALATING" {
		t.Errorf("err %v state %s; want the start's error and the recorded ESCALATING", err, res.Investigation.State)
	}
	w = escalatingWrite(escalateOwn)
	if res, err := writeRunnerWith(t, w, nil, nil).RunWrite(context.Background(), sess, turn); err != nil || res.Investigation.State != "ESCALATING" {
		t.Errorf("no port: err %v state %s; want ESCALATING and no error", err, res.Investigation.State)
	}
}

// DEBT-66, AGENT-08: an ESCALATE that Trust reaches on the re-evaluation after a spent dispatch budget, or after a verdict that was not ACHIEVED, starts the escalation once and
// dispatches nothing more.
func TestAnEscalateAfterARecoveryStartsOneEscalationAndDispatchesNothingMore(t *testing.T) {
	cases := map[string]func(*wfakes){
		"a spent dispatch budget": func(w *wfakes) {
			w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptBudgetSpent}}
		},
		"a verdict that was not achieved": func(w *wfakes) {
			w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
		},
	}
	for name, set := range cases {
		w := escalatingWrite(writeDecision("grt_AA11"), escalateOwn)
		set(w)
		e := &escPort{}
		res, err := writeRunnerWith(t, w, e, &queuePort{queue: testQueue}).RunWrite(context.Background(), sess, turn)
		if err != nil || res.Investigation.State != "ESCALATING" || len(e.reqs) != 1 || e.reqs[0].DispositionDecisionID != "dec_ZZ99" {
			t.Errorf("%s: err %v, state %s, starts %+v; want one start for dec_ZZ99 and ESCALATING", name, err, res.Investigation.State, e.reqs)
		}
		if w.nExec != 1 {
			t.Errorf("%s: executes %d; want the one dispatch of the first grant and no other", name, w.nExec)
		}
	}
}

// DEBT-66: a resumed write whose recovery ends in ESCALATE starts the escalation too (ResumeWrite reaches the same evaluate).
func TestAResumedWriteWhoseRecoveryEscalatesStartsTheEscalation(t *testing.T) {
	w := escalatingWrite(escalateOwn)
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
	w.progress = orchestrator.Progress{GrantSpent: true, DispatchAttempted: true}
	e := &escPort{}
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "AWAITING_VERIFICATION"}
	res, err := writeRunnerWith(t, w, e, &queuePort{queue: testQueue}).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_BB22"))
	if err != nil || res.Investigation.State != "ESCALATING" || len(e.reqs) != 1 {
		t.Fatalf("err %v, state %s, starts %+v; want ESCALATING and one start", err, res.Investigation.State, e.reqs)
	}
}

// A891: the queue is the pack's, asked of the queue port with the decision; nothing starts without one, and a queue that is not a pack queue name is refused.
func TestNothingStartsWithoutAQueueFromThePack(t *testing.T) {
	boom := errors.New("synthetic")
	cases := map[string]struct {
		q    orchestrator.EscalationQueues
		want error
	}{
		"no queue port":          {nil, orchestrator.ErrEscalationNoQueue},
		"the port fails":         {&queuePort{err: boom}, boom},
		"an empty queue":         {&queuePort{}, orchestrator.ErrEscalationNoQueue},
		"a lower-case queue":     {&queuePort{queue: "ops"}, orchestrator.ErrEscalationNoQueue},
		"a queue with a newline": {&queuePort{queue: "OPS\n"}, orchestrator.ErrEscalationNoQueue},
		"a queue of 65 letters":  {&queuePort{queue: strings.Repeat("A", 65)}, orchestrator.ErrEscalationNoQueue},
	}
	for name, c := range cases {
		f := escalating("dec_ZZ99", "int_AA11")
		tab, err := orchestrator.LoadTable()
		if err != nil {
			t.Fatal(err)
		}
		r, err := orchestrator.NewRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: f, Evidence: f, Trust: f, Explainer: f, Recorder: f, Admissions: f})
		if err != nil {
			t.Fatal(err)
		}
		re := &escPort{}
		r.WithEscalation(re)
		if c.q != nil {
			r.WithEscalationQueues(c.q)
		}
		if res, err := r.RunRead(context.Background(), sess, turn); !errors.Is(err, c.want) || len(re.reqs) != 0 || res.Investigation.State != "ESCALATING" {
			t.Errorf("%s (read path): err %v, starts %d, state %s; want %v, nothing started and the recorded ESCALATING", name, err, len(re.reqs), res.Investigation.State, c.want)
		}
		w := escalatingWrite(escalateOwn)
		e := &escPort{}
		res, err := writeRunnerWith(t, w, e, c.q).RunWrite(context.Background(), sess, turn)
		if !errors.Is(err, c.want) || len(e.reqs) != 0 || res.Investigation.State != "ESCALATING" {
			t.Errorf("%s (write path): err %v, starts %d, state %s; want %v, nothing started and the recorded ESCALATING", name, err, len(e.reqs), res.Investigation.State, c.want)
		}
	}
}

// A1405 (REQ-TRU-014, INV-07, INV-21; AGENT-08): an ESCALATE from the governed gate is a Record-only handoff. The decision and the move to ESCALATING on the Record are the handoff record; the
// run returns with no error, starts no escalation workflow even with a queue and a port wired (as when a clock is added to the governed profile), and dispatches nothing.
func TestAGovernedEscalateOnTheWritePathIsARecordOnlyHandoff(t *testing.T) {
	d := escalateOwn
	d.Governed = true
	w := escalatingWrite(d)
	e := &escPort{}
	q := &queuePort{queue: testQueue}
	res, err := writeRunnerWith(t, w, e, q).RunWrite(context.Background(), sess, turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("err %v state %s; want ESCALATING and no error", err, res.Investigation.State)
	}
	if len(e.reqs) != 0 || len(q.asked) != 0 || w.nExec != 0 {
		t.Errorf("starts %d, queue asked %v, executes %d; want none of them", len(e.reqs), q.asked, w.nExec)
	}
	// With no queue wired at all (the governed profiles have no clock) the run still returns cleanly.
	w2 := escalatingWrite(d)
	if res, err := writeRunnerWith(t, w2, &escPort{}, nil).RunWrite(context.Background(), sess, turn); err != nil || res.Investigation.State != "ESCALATING" {
		t.Errorf("no queue: err %v state %s; want ESCALATING and no error", err, res.Investigation.State)
	}
}

// A1405: the ordinary ESCALATE keeps its workflow exactly as it is (the test above this one's neighbour, restated for the governed flag being false).
func TestAnOrdinaryEscalateStillStartsTheEscalationAfterTheGovernedRule(t *testing.T) {
	w := escalatingWrite(escalateOwn)
	e := &escPort{}
	if _, err := writeRunnerWith(t, w, e, &queuePort{queue: testQueue}).RunWrite(context.Background(), sess, turn); err != nil || len(e.reqs) != 1 {
		t.Fatalf("err %v starts %d; want one start", err, len(e.reqs))
	}
}

// EXE-18 (REQ-TRU-010; A1853, A1893): a matter whose pack delivers its handoff itself starts no escalation case beside it, on either path, and that is no failure of the run.
func TestAMatterWhosePackDeliversItsHandoffStartsNoCase(t *testing.T) {
	q := &queuePort{queue: testQueue, err: orchestrator.ErrDeliveredByPack}
	f := escalating("dec_ZZ99", "int_AA11")
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: f, Evidence: f, Trust: f, Explainer: f, Recorder: f, Admissions: f})
	if err != nil {
		t.Fatal(err)
	}
	read, write := &escPort{}, &escPort{}
	r.WithEscalation(read)
	r.WithEscalationQueues(q)
	if res, err := r.RunRead(context.Background(), sess, turn); err != nil || len(read.reqs) != 0 || res.Investigation.State != "ESCALATING" {
		t.Errorf("read path: err %v, starts %d, state %s; want no error, no start and ESCALATING", err, len(read.reqs), res.Investigation.State)
	}
	w := escalatingWrite(escalateOwn)
	if res, err := writeRunnerWith(t, w, write, q).RunWrite(context.Background(), sess, turn); err != nil || len(write.reqs) != 0 || w.nExec != 0 || res.Investigation.State != "ESCALATING" {
		t.Errorf("write path: err %v, starts %d, state %s; want no error, no start and ESCALATING", err, len(write.reqs), res.Investigation.State)
	}
}
