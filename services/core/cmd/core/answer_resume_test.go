package main

// AMB-05 (REQ-AMB-006, US-11, EC-T06; INV-06, INV-12, INV-16, INV-30, EC-E16, AGENT-16): the wait for an answer, from the question to the lapse and back, through the mounted route and the write
// runner. Real: PostgreSQL, the Record chain, the transition table, the timer in the Temporal test environment (its clock is simulated, no test waits), the times of the shipped pack, the evidence
// rows, the candidate read and Trust up to the question. Doubles: the gates before T7, what the evidence reads say, the Record lookup of the first input. All data is SYNTHETIC.

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const resReasked = "INVESTIGATION_STATE_CHANGED EVIDENCE_READ CANDIDATES_RESOLVED DECISION_MADE CLARIFICATION_REQUESTED INVESTIGATION_STATE_CHANGED"

// resWentOn is an evaluation of an answer that settled the reference (A1969): nothing more is asked.
const resWentOn = "INVESTIGATION_STATE_CHANGED EVIDENCE_READ CANDIDATES_RESOLVED DECISION_MADE TRUST_REFUSED INVESTIGATION_STATE_CHANGED"

// evidenceAfter checks the card's "done when": each decision after the resume was made on its own evidence, and every item of it was read after the resume.
func (w *resWorld) evidenceAfter(before int) {
	w.t.Helper()
	var decisions, late int
	if err := w.admin.QueryRow(clzCtx(w.t), `WITH r AS (SELECT seq, at FROM record_event WHERE event_type = 'INVESTIGATION_RESUMED')
		SELECT (SELECT count(*) FROM record_event d, r WHERE d.event_type = 'DECISION_MADE' AND d.seq > r.seq),
		       (SELECT count(*) FROM evidence_item e, r WHERE e.evidence_id = ANY($1) AND e.read_at > r.at)`, w.ev.reads[before:]).Scan(&decisions, &late); err != nil {
		w.t.Fatal(err)
	}
	if used := len(w.ev.reads) - before; used == 0 || used != decisions || late != used {
		w.t.Errorf("%d decisions after the resume on %d evidence items, %d of them read after it; want one item for each decision and all of them after", decisions, used, late)
	}
}

// US-11: thirty minutes without an answer and the investigation is DORMANT; the person comes back in a new session within the 72 hours. The old options do not stand: the investigation is resumed on
// the Record, all evidence is read again, the candidate set is version 2 and the person is asked from it. The answer to that question makes intent version 2, decided on evidence read after the resume.
func TestAMB05US11AResumeReadsAllEvidenceAgainAndCountsANewCandidateSet(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	n := len(w.events())
	if res := w.timer(2); res.Status != workflows.LapseStatusRearm || strings.Join(res.Applied, " ") != "EXPIRE_OPTIONS GO_DORMANT" || w.clk.Now().Sub(clzNow) != 30*time.Minute {
		t.Fatalf("timer %+v at %v; want the options and then dormancy at thirty minutes", res, w.clk.Now().Sub(clzNow))
	}
	if ev := w.since(n); ev != "CLARIFICATION_EXPIRED INVESTIGATION_STATE_CHANGED" || w.state() != "DORMANT" {
		t.Fatalf("events %s, state %s", ev, w.state())
	}
	w.clk.Advance(48 * time.Hour)
	n, before := len(w.events()), len(w.ev.reads)
	w.refused("the old question", w.post(q.ClarificationId, "opt_1"), http.StatusConflict, "STALE_CANDIDATE_SET", 1)
	if ev := w.since(n); ev != "INVESTIGATION_RESUMED INVESTIGATION_STATE_CHANGED "+resReasked || w.state() != "AWAITING_CLARIFICATION" {
		t.Fatalf("events %s, state %s; want the resume, a fresh evaluation and a new question", ev, w.state())
	}
	next := w.lastQuestion()
	if next.ClarificationId == q.ClarificationId || int(*next.CandidateSetVersion) != int(*q.CandidateSetVersion)+1 {
		t.Fatalf("the question after the resume %+v; want the next version of the set", next)
	}
	n = len(w.events())
	if rec := w.post(next.ClarificationId, "opt_1"); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s; events %s", rec.Code, rec.Body.String(), w.since(n))
	}
	// A1969: the person's right answer settles the reference, though it was asked in the last round (the re-asked question counts as one, AMB-02): Trust decides on version 2 and is asked whether the target
	// is theirs. This world's ownership says no, so the run ends there.
	if got := w.latest(); got.Version != 2 || got.Supersedes != ansIntent+"@1" || w.state() != "REJECTED" || len(w.owns.asked) != 1 {
		t.Errorf("stored %+v, state %s, events %s", got, w.state(), w.since(n))
	}
	w.evidenceAfter(before)
}

// REQ-AMB-006, A790: 72 hours after the last activity the investigation is EXPIRED by its timer, and a later answer is refused with nothing read, decided or written.
func TestAMB05After72HoursTheInvestigationIsExpiredAndAnAnswerRunsNothing(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	if res := w.timer(6); res.Status != workflows.LapseStatusExpired || w.clk.Now().Sub(clzNow) != 72*time.Hour || w.state() != "EXPIRED" {
		t.Fatalf("timer %+v at %v, state %s", res, w.clk.Now().Sub(clzNow), w.state())
	}
	n := len(w.events())
	w.refused("after the expiry", w.post(q.ClarificationId, "opt_1"), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 1)
	if len(w.events()) != n || len(w.ev.reads) != 0 {
		t.Errorf("events %s, %d reads; want nothing", w.since(n), len(w.ev.reads))
	}
}

// INV-30: no timer ever ran (its start was lost, or Temporal was). The answer applies what is due before it is taken, so the result is the one the timer would have led to.
func TestAMB05AnAnswerFindsTheSameInvestigationWhenTheTimerWasLost(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		after        time.Duration
		status       int
		code, events string
		state        string
	}{
		"options": {10 * time.Minute, http.StatusConflict, "STALE_CANDIDATE_SET", "CLARIFICATION_EXPIRED INVESTIGATION_STATE_CHANGED " + resReasked, "AWAITING_CLARIFICATION"},
		"dormant": {40 * time.Minute, http.StatusConflict, "STALE_CANDIDATE_SET", "CLARIFICATION_EXPIRED INVESTIGATION_STATE_CHANGED INVESTIGATION_RESUMED INVESTIGATION_STATE_CHANGED " + resReasked, "AWAITING_CLARIFICATION"},
		"a second before the expiry": {72*time.Hour - time.Second, http.StatusConflict, "STALE_CANDIDATE_SET",
			"CLARIFICATION_EXPIRED INVESTIGATION_STATE_CHANGED INVESTIGATION_RESUMED INVESTIGATION_STATE_CHANGED " + resReasked, "AWAITING_CLARIFICATION"},
		"expired": {72 * time.Hour, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "CLARIFICATION_EXPIRED INVESTIGATION_STATE_CHANGED INVESTIGATION_STATE_CHANGED", "EXPIRED"},
	} {
		w := newResWorld(t)
		q := w.ask()
		n := len(w.events())
		w.clk.Advance(c.after)
		w.refused(name, w.post(q.ClarificationId, "opt_1"), c.status, c.code, 1)
		if ev := w.since(n); ev != c.events || w.state() != c.state {
			t.Errorf("%s: events %s, state %s; want %s and %s", name, ev, w.state(), c.events, c.state)
		}
	}
}

// An answer in time moves its investigation: the next version, fresh evidence, Trust, and the arrow of its decision.
func TestAMB05AnAnswerInTimeContinuesItsInvestigation(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	n := len(w.events())
	if rec := w.post(q.ClarificationId, "opt_1"); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if ev := w.since(n); ev != "CLARIFICATION_ANSWERED INTENT_ADMITTED INVESTIGATION_STATE_CHANGED "+resWentOn || w.state() != "REJECTED" || len(w.ev.reads) != 1 {
		t.Errorf("events %s, state %s, %d reads", ev, w.state(), len(w.ev.reads))
	}
	n = len(w.events())
	w.refused("the same answer again", w.post(q.ClarificationId, "opt_1"), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 2)
	if len(w.events()) != n {
		t.Errorf("a replay wrote %s", w.since(n))
	}
}

// INV-12, EC-T06: another person's session, or another tenant's, finds no question. Nothing is resumed, and not even a due lapse is applied for it.
func TestAMB05AnotherPersonCannotResumeAnInvestigation(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	w.clk.Advance(40 * time.Minute)
	n := len(w.events())
	w.refused("another person", w.postAs(clzTenant, "usr_bob", w.nextTurn(), string(q.ClarificationId), "opt_1"), http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED", 1)
	w.refused("another tenant", w.postAs("ten_bb", clzUser, w.nextTurn(), string(q.ClarificationId), "opt_1"), http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED", 1)
	w.refused("an unknown question", w.post("clr_NoSuchOne", "opt_1"), http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED", 1)
	if len(w.events()) != n || w.state() != "AWAITING_CLARIFICATION" {
		t.Errorf("events %s, state %s; want nothing changed", w.since(n), w.state())
	}
}

// EC-E16, REQ-AMB-006: the evaluation after the resume died. The resume stands and is not made twice: while that evaluation could still run the answer is told to wait, and after that it runs the
// evaluation again from where the row stands.
func TestAMB05AResumeWhoseEvaluationDiedIsFinishedByTheNextAnswer(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	w.clk.Advance(time.Hour)
	w.ev.err = errors.New("synthetic: the evidence cannot be read")
	w.refused("the evidence failed", w.post(q.ClarificationId, "opt_1"), http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", 1)
	if w.state() != "EVALUATING" {
		t.Fatalf("state %s", w.state())
	}
	w.ev.err = nil
	n := len(w.events())
	w.refused("at once", w.post(q.ClarificationId, "opt_1"), http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", 1)
	if len(w.events()) != n {
		t.Fatalf("events %s; want nothing while the evaluation could still run", w.since(n))
	}
	w.clk.Advance(30 * time.Second) // the run timeout of this composition
	w.refused("after the run timeout", w.post(q.ClarificationId, "opt_1"), http.StatusConflict, "STALE_CANDIDATE_SET", 1)
	if ev := w.since(n); ev != strings.TrimPrefix(resReasked, "INVESTIGATION_STATE_CHANGED ") || w.state() != "AWAITING_CLARIFICATION" || strings.Count(strings.Join(w.events(), " "), "INVESTIGATION_RESUMED") != 1 {
		t.Errorf("events %s, state %s", ev, w.state())
	}
}

// A806: the answer was saved and its evaluation died. The same answer again saves nothing and finishes the evaluation.
func TestAMB05ASavedAnswerWhoseEvaluationDiedIsFinishedByTheSameAnswer(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	w.ev.err = errors.New("synthetic: the evidence cannot be read")
	w.refused("the evidence failed", w.post(q.ClarificationId, "opt_1"), http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", 2)
	w.ev.err = nil
	w.clk.Advance(30 * time.Second)
	n := len(w.events())
	if rec := w.post(q.ClarificationId, "opt_1"); rec.Code != http.StatusAccepted || w.latest().Version != 2 {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if ev := w.since(n); ev != strings.TrimPrefix(resWentOn, "INVESTIGATION_STATE_CHANGED ") || len(w.ev.reads) != 1 {
		t.Errorf("events %s, %d reads", ev, len(w.ev.reads))
	}
}

// INV-07, AGENT-08: an investigation in evaluation that has spent a grant is recovery's, however old the run: no answer evaluates it again.
func TestAMB05AnAnswerNeverRestartsAnEvaluationThatSpentAGrant(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	w.move("AWAITING_CLARIFICATION", "INTERPRETING", 3)
	w.move("INTERPRETING", "EVALUATING", 4)
	w.append("GRANT_SPENT", "grt_synth01", nil)
	w.clk.Advance(time.Hour)
	n := len(w.events())
	w.refused("spent", w.post(q.ClarificationId, "opt_1"), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 1)
	if len(w.events()) != n || len(w.ev.reads) != 0 {
		t.Errorf("events %s", w.since(n))
	}
}

// INV-17's rule for a resume: two answers at the same moment to a dormant investigation make one resume and one new question.
func TestAMB05TwoAnswersAtOnceResumeOnce(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	q := w.ask()
	w.clk.Advance(time.Hour)
	turns := []string{w.nextTurn(), w.nextTurn()}
	var wg sync.WaitGroup
	for i := range turns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = w.postAs(clzTenant, clzUser, turns[i], string(q.ClarificationId), "opt_1")
		}()
	}
	wg.Wait()
	all := strings.Join(w.events(), " ")
	if strings.Count(all, "INVESTIGATION_RESUMED") != 1 || strings.Count(all, "CLARIFICATION_EXPIRED") != 1 || strings.Count(all, "CLARIFICATION_REQUESTED") != 2 || w.state() != "AWAITING_CLARIFICATION" {
		t.Errorf("events %s, state %s; want one resume, one expiry and one new question", all, w.state())
	}
}

// REQ-AMB-006: a question that came late still has its options open when the investigation goes DORMANT. They do not stand after it: the person chooses from the set that was read again.
func TestAMB05OptionsStillOpenAtDormancyDoNotStandAfterTheResume(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	w.clk.Advance(25 * time.Minute)
	q := w.ask()
	w.clk.Advance(6 * time.Minute)
	n := len(w.events())
	w.refused("options five minutes old", w.post(q.ClarificationId, "opt_1"), http.StatusConflict, "STALE_CANDIDATE_SET", 1)
	if ev := w.since(n); ev != "INVESTIGATION_STATE_CHANGED INVESTIGATION_RESUMED INVESTIGATION_STATE_CHANGED "+resReasked {
		t.Errorf("events %s", ev)
	}
}

// INV-16: with a part missing the route keeps the handlers it had and the gap is named; with no route there is nothing to say.
func TestAMB05AMissingPartOfTheContinuationIsANamedGap(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	m := *w.c.Messages
	full, ok := m.Options.(*answerContinuation)
	if !ok {
		t.Fatalf("with every part the options are %T", m.Options)
	}
	m.Options = full.handlers
	for name, drop := range map[string]func(*Components, **orchestratorRecorder, **orchestrator.WriteRunner){
		"no runner":     func(_ *Components, _ **orchestratorRecorder, r **orchestrator.WriteRunner) { *r = nil },
		"no stores":     func(_ *Components, r **orchestratorRecorder, _ **orchestrator.WriteRunner) { *r = nil },
		"no timer":      func(c *Components, _ **orchestratorRecorder, _ **orchestrator.WriteRunner) { c.Messages.lapses = nil },
		"no Record":     func(c *Components, _ **orchestratorRecorder, _ **orchestrator.WriteRunner) { c.Records = nil },
		"no admissions": func(c *Components, _ **orchestratorRecorder, _ **orchestrator.WriteRunner) { c.Ports.Admissions = nil },
	} {
		c, route, rec, runner := w.c, m, w.in.rec, w.runner
		c.Messages = &route
		drop(&c, &rec, &runner)
		got, gaps, err := buildAnswerContinuation(c, rec, runner)
		if _, same := got.Messages.Options.(optionAnswers); err != nil || !same || len(gaps) != 1 || gaps[0] != answersGap {
			t.Errorf("%s: %T, gaps %v, %v", name, got.Messages.Options, gaps, err)
		}
	}
	if _, gaps, err := buildAnswerContinuation(Components{}, w.in.rec, nil); err != nil || len(gaps) != 0 {
		t.Errorf("no route: gaps %v, %v", gaps, err)
	}
}
