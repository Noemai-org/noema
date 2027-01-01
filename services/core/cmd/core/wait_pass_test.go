package main

// wait_pass_test.go: a wait and its evaluation outlive one fault, one busy hour and any number of notices (OUT-04; REQ-RES-005, REQ-RCV-001, REQ-INP-004, INV-30). SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// failedOnce is a wait whose evaluation met one fault: the row is in EVALUATING and nothing runs it.
func failedOnce(t *testing.T) *wtWorld {
	t.Helper()
	w := newWtWorld(t)
	w.verified()
	w.waitsUntil(w.clk.Now().Add(-time.Minute))
	w.runner.then = func(wtCall) error { return errors.New("synthetic: the database was away for a second") }
	if a, err := w.lapses.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || !a.Applied {
		t.Fatal(a, err)
	}
	w.cont.wg.Wait()
	w.again() // from here on everything works
	return w
}

// REQ-RES-005, REQ-RCV-001: the same process runs a failed evaluation again, under the same key, and one that ended is not run once more.
func TestOUT04OneFailedEvaluationDoesNotLoseTheWait(t *testing.T) {
	t.Parallel()
	w := failedOnce(t)
	w.clk.Advance(w.cont.run + time.Second)
	for range 2 {
		w.cont.pass(clzCtx(t))
		w.cont.wg.Wait()
	}
	calls := w.runner.made()
	if len(calls) != 2 || calls[0].turn != calls[1].turn || w.state() != "WAITING" {
		t.Errorf("%d evaluations, state %s: %+v", len(calls), w.state(), calls)
	}
}

// AGENT-08: an evaluation that may still run is not run beside itself, by the Record's times or by what this process knows.
func TestOUT04APassLeavesAnEvaluationThatMayStillRun(t *testing.T) {
	t.Parallel()
	w := failedOnce(t)
	w.cont.pass(clzCtx(t)) // the Record moved less than a run ago: another process may have it
	w.cont.wg.Wait()
	if n := len(w.runner.made()); n != 1 {
		t.Fatalf("%d evaluations before the run's time is over", n)
	}
	if got := w.failed.all(); strings.Count(got, "inv_") != 1 {
		t.Fatalf("an evaluation that may still run is no failure: %s", got)
	}
	w.clk.Advance(w.cont.run + time.Second)
	held, entered := make(chan struct{}), make(chan struct{}, 2)
	ends := w.runner.then // a run that ends moves its investigation
	w.runner.then = func(c wtCall) error { entered <- struct{}{}; <-held; return ends(c) }
	w.cont.pass(clzCtx(t))
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the failed evaluation was not run again")
	}
	w.clk.Advance(w.cont.run + time.Second) // the clock jumps while it runs
	w.cont.pass(clzCtx(t))
	w.cont.wg.Add(1)
	go w.cont.evaluate(clzTenant, w.about(), w.cont.wg.Done) // nor by one that found a place at the same moment
	close(held)
	w.cont.wg.Wait()
	if n := len(w.runner.made()); n != 2 {
		t.Errorf("%d evaluations; want the failed one and one more", n)
	}
}

// AGENT-08, INV-30: an evaluation that waited for a place until another had ended it finds the row moved, and does nothing: Trust is not asked for an evaluation that is over.
func TestOUT04AnEvaluationThatEndedMeanwhileIsNotRunAgain(t *testing.T) {
	t.Parallel()
	w := failedOnce(t)
	before := w.about()
	w.clk.Advance(w.cont.run + time.Second)
	w.cont.pass(clzCtx(t))
	w.cont.wg.Wait()
	w.cont.wg.Add(1)
	w.cont.evaluate(clzTenant, before, w.cont.wg.Done)
	if n := len(w.runner.made()); n != 2 {
		t.Errorf("%d evaluations; want the failed one and one more", n)
	}
	if got := w.failed.all(); strings.Count(got, "inv_") != 1 {
		t.Errorf("an evaluation that is over is no failure: %s", got)
	}
}

// INV-07: an evaluation whose conversation spent a grant is a person's or recovery's, never the pass's.
func TestOUT04APassLeavesAnEvaluationThatSpentAGrant(t *testing.T) {
	t.Parallel()
	w := failedOnce(t)
	w.append("GRANT_SPENT", "grt_synth01", nil)
	w.clk.Advance(w.cont.run + time.Second)
	w.cont.pass(clzCtx(t))
	w.cont.wg.Wait()
	if n := len(w.runner.made()); n != 1 {
		t.Errorf("%d evaluations", n)
	}
}

// unreadableRecord is a Record that cannot be read now.
type unreadableRecord struct{}

func (unreadableRecord) Chain(context.Context, string) ([]chain.Row, error) {
	return nil, errors.New("synthetic: the Record cannot be read")
}

// INV-07: with no Record to say whether a grant was spent, nothing is run; the round says so and the next one asks again.
func TestOUT04APassRunsNothingWhenTheRecordCannotBeRead(t *testing.T) {
	t.Parallel()
	w := failedOnce(t)
	w.clk.Advance(w.cont.run + time.Second)
	w.cont.rows = unreadableRecord{}
	w.cont.pass(clzCtx(t))
	w.cont.wg.Wait()
	if n := len(w.runner.made()); n != 1 || !strings.Contains(w.failed.all(), "the Record cannot be read") {
		t.Errorf("%d evaluations, reported %s", n, w.failed.all())
	}
}

// REQ-RES-005: the timer of a wait gives up when every place stays taken for all its rounds. A pass starts it again, for the wait whose time has come and no other.
func TestOUT04ABusyHourDoesNotLoseTheWait(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waitsUntil(w.clk.Now().Add(time.Hour))
	var started []string
	w.cont.rearm = func(_ context.Context, tenant, id string, version int64) {
		started = append(started, fmt.Sprintf("%s %s %d", tenant, id, version))
	}
	w.cont.pass(clzCtx(t))
	if len(started) != 0 {
		t.Fatalf("a timer that sleeps was started again: %v", started)
	}
	for range cap(w.cont.slots) {
		w.cont.slots <- struct{}{}
	}
	w.clk.Advance(2 * time.Hour)
	if a, err := w.lapses.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); !errors.Is(err, errWaitBusy) || a.Applied {
		t.Fatal(a, err)
	}
	for range cap(w.cont.slots) {
		<-w.cont.slots
	}
	w.cont.pass(clzCtx(t))
	if want := fmt.Sprintf("%s %s %d", clzTenant, resInv, w.about().Investigation.Version); len(started) != 1 || started[0] != want {
		t.Errorf("started %v; want %q", started, want)
	}
}

// REQ-INP-004, REQ-RCV-004: a notice is nothing the run did, so it does not make a run that died look alive to the person.
func TestOUT04ANoticeDoesNotMakeADeadRunLookAlive(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.move("RECEIVED", "INTERPRETING", 0)
	w.move("INTERPRETING", "EVALUATING", 1) // the process died here
	a := &answerContinuation{rows: w.cont.rows, clock: w.clk, run: w.cont.run}
	corr := w.about().CorrelationID
	if err := a.stopped(clzCtx(t), clzTenant, corr); !errors.Is(err, errAnswerInFlight) {
		t.Fatalf("a run that may still go on: %v", err)
	}
	w.clk.Advance(w.cont.run + time.Second)
	if err := a.stopped(clzCtx(t), clzTenant, corr); err != nil {
		t.Fatalf("control: the run ended, got %v", err)
	}
	for i := range 3 {
		w.clk.Advance(w.cont.run - time.Second)
		if _, err := w.in.rec.stores[clzTenant].Accept(clzCtx(t), clzTenant, fmt.Sprintf("ibe_HO0%d", i), investigations.Inbound{Source: wtSource, EventID: fmt.Sprintf("evt-%d", i), EventType: "thing.changed",
			SubjectRef: wtSubject, BodyHash: "sha256:0000000000000000000000000000000000000000000000000000000000000000", OccurredAt: w.clk.Now()}, w.clk.Now()); err != nil {
			t.Fatal(err)
		}
		if err := a.stopped(clzCtx(t), clzTenant, corr); err != nil {
			t.Errorf("notice %d: the person is told %v", i, err)
		}
	}
}

// A2160, AGENT-16: the pack says how often an evaluation that fails is run again, and each repeat is said to the operator with the time the wait ended, which shows how long the person has been without an
// answer. Neither the fault's text nor the tenant is said (AGENT-13).
func TestOUT04AnEvaluationThatKeepsFailingIsSaidAtEveryRepeat(t *testing.T) {
	t.Parallel()
	w := failedOnce(t)
	w.cont.repeats = func(string, string) int { return 4 } // more than this test makes
	w.runner.then = func(wtCall) error { return errors.New("synthetic: fails the same way each time") }
	log := &bytes.Buffer{}
	w.cont.log = slog.New(slog.NewTextHandler(log, nil))
	ended := w.clk.Now()
	for n := range 3 {
		w.clk.Advance(w.cont.run + time.Second)
		w.cont.pass(clzCtx(t))
		w.cont.wg.Wait()
		if got := strings.Count(log.String(), "investigation_id="+resInv+" since="+ended.Format(time.RFC3339)+" repeat="); got != n+1 {
			t.Fatalf("%d repeats, said %d times: %s", n+1, got, log)
		}
	}
	if w.state() != "EVALUATING" || strings.Contains(log.String(), "synthetic") || strings.Contains(log.String(), clzTenant) {
		t.Errorf("state %s, log %s", w.state(), log)
	}
	w.again()
	w.round()
	at := log.Len()
	w.round()
	if w.state() != "WAITING" || log.Len() != at {
		t.Errorf("state %s; after it ended the log still says %s", w.state(), log.String()[at:])
	}
}
