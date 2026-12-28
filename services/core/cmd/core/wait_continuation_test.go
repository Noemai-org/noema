package main

// OUT-04 (REQ-RES-005 "a watch and a deadline", REQ-STM-001, REQ-EXE-006; INV-07, INV-30; EC-T01): the time a WAIT named ends the wait, one move wins, and what a stopped process owes is run. SYNTHETIC.

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// waitNoIDs is the id source of an Appender that can append nothing.
type waitNoIDs struct{}

func (waitNoIDs) ID(string) (string, error) { return "", io.ErrClosedPipe }

func brokenAppender(real *chain.Appender) *chain.Appender {
	broken := *real
	broken.IDs = waitNoIDs{}
	return &broken
}

// The time is the present wait's: not before it, at it, once.
func TestOUT04TheTimeOfTheWaitEndsItOnce(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	due := w.clk.Now().Add(time.Hour).Truncate(time.Second)
	w.waitsUntil(due)
	p := w.lapses
	got, err := p.NextLapse(clzCtx(t), clzTenant, resInv)
	if err != nil || got.Action != waitDue || !got.DueAt.Equal(due) {
		t.Fatalf("due %+v, %v; want %v", got, err, due)
	}
	w.clk.Advance(due.Sub(w.clk.Now()) - time.Millisecond)
	if a, err := p.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || a.Applied || w.state() != "WAITING" {
		t.Fatalf("before its time: %+v, %v, state %s", a, err, w.state())
	}
	w.clk.Advance(time.Millisecond)
	if a, err := p.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || !a.Applied {
		t.Fatalf("at its time: %+v, %v", a, err)
	}
	if a, err := p.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || a.Applied {
		t.Errorf("a second time: %+v, %v", a, err)
	}
	w.cont.wg.Wait()
	if len(w.runner.made()) != 1 || w.triggers() != "DEADLINE 4" || w.count("INBOUND_EVENT_RECEIVED") != 0 {
		t.Errorf("%d evaluations, triggers %s", len(w.runner.made()), w.triggers())
	}
}

// A wait with no recorded time has nothing due: no time is made up for it.
func TestOUT04AWaitWithNoRecordedTimeHasNothingDue(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	p := w.lapses
	if got, err := p.NextLapse(clzCtx(t), clzTenant, resInv); err != nil || got.Action != "" {
		t.Errorf("due %+v, %v", got, err)
	}
	if a, err := p.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || a.Applied {
		t.Errorf("applied %+v, %v", a, err)
	}
	if _, err := p.NextLapse(clzCtx(t), "ten_bb", resInv); err == nil {
		t.Error("another tenant's investigation was read")
	}
}

// The one timer workflow, with simulated time, ends the wait. The question's rules still have theirs.
func TestOUT04TheTimerEndsTheWait(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waitsUntil(w.clk.Now().Add(time.Hour))
	w.timer(lapseRounds)
	w.cont.wg.Wait()
	if len(w.runner.made()) != 1 || w.triggers() != "DEADLINE 4" {
		t.Errorf("%d evaluations, triggers %s", len(w.runner.made()), w.triggers())
	}
}

// The timer starts when the wait begins, and again for each waiting investigation when the process starts (INV-30).
func TestOUT04ATimerIsStartedForEachWait(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits() // no worker yet: this start is lost
	c := &timerStartRecorder{}
	w.start(c)
	want := "lapse_" + clzTenant + "_" + resInv + "_"
	if len(c.calls) != 1 || c.calls[0].opts.ID != want+"3" {
		t.Fatalf("a restart started %+v; want the one that waits", c.calls)
	}
	w.move("WAITING", "EVALUATING", 3)
	w.move("EVALUATING", "WAITING", 4)
	if len(c.calls) != 2 || c.calls[1].opts.ID != want+"5" {
		t.Errorf("a new wait started %d; want a timer of its own", len(c.calls))
	}
}

// A person who writes is not told that the time came first: catching up applies the question's rules and never a wait's time.
func TestOUT04CatchingUpLeavesTheWaitToThePerson(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waitsUntil(w.clk.Now().Add(-time.Minute))
	if err := w.lapses.CatchUp(clzCtx(t), clzTenant, resInv); err != nil || w.state() != "WAITING" {
		t.Errorf("state %s, %v", w.state(), err)
	}
}

// REQ-STM-001: notices, times and a message at once move the row exactly once.
func TestOUT04OneOfManyMovesTheRow(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waitsUntil(w.clk.Now().Add(-time.Minute))
	w.cont.slots = make(chan struct{}, 8)
	a := w.about()
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	win := func(ok bool, err error) {
		mu.Lock()
		defer mu.Unlock()
		if ok {
			won++
		}
		if err != nil {
			t.Error(err)
		}
	}
	do := func(f func()) {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	for range 3 {
		do(func() { win(w.cont.begin(clzCtx(t), clzTenant, a, investigations.CauseDeadline, "")) })
		do(func() { win(w.cont.expire(clzCtx(t), clzTenant, resInv)) })
		do(func() {
			err := w.in.rec.AppendChange(clzCtx(t), orchestrator.Session{TenantID: clzTenant, PrincipalID: clzUser}, orchestrator.Change{ID: resInv, From: "WAITING", To: "EVALUATING", FromVersion: 3, ToVersion: 4})
			if errors.Is(err, orchestrator.ErrStaleVersion) {
				win(false, nil)
				return
			}
			win(err == nil, err)
		})
	}
	wg.Wait()
	w.cont.wg.Wait()
	if won != 1 || w.about().Investigation.Version != 4 {
		t.Errorf("%d moves, version %d; want one", won, w.about().Investigation.Version)
	}
	if n := len(w.runner.made()); n > 1 {
		t.Errorf("%d evaluations", n)
	}
}

// INV-30: a process that stopped after the move and before or during the evaluation owes it. The next one runs it, under the same key, and one that ended is not run again.
func TestOUT04AnEvaluationThatDidNotEndIsRunAfterARestart(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.runner.then = func(wtCall) error { return errors.New("synthetic: the process stopped here") }
	w.waits()
	if moved, err := w.cont.begin(clzCtx(t), clzTenant, w.about(), investigations.CauseDeadline, ""); err != nil || !moved {
		t.Fatal(moved, err)
	}
	w.cont.wg.Wait()
	if !strings.Contains(w.failed.all(), resInv) {
		t.Fatalf("the failure was not reported: %s", w.failed.all())
	}
	w.again()
	for range 2 {
		next := w.process()
		next.resume(clzCtx(t))
		next.wg.Wait()
	}
	calls := w.runner.made()
	if len(calls) != 2 || calls[0].turn != calls[1].turn || w.state() != "WAITING" {
		t.Errorf("%d evaluations, state %s: %+v", len(calls), w.state(), calls)
	}
}

// An evaluation that a person's message began is not one a trigger owes.
func TestOUT04OnlyATriggersEvaluationIsRunAgain(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	w.move("WAITING", "EVALUATING", 3)
	w.cont.resume(clzCtx(t))
	w.cont.wg.Wait()
	w.move("EVALUATING", "WAITING", 4)
	w.runner.then = func(c wtCall) error { w.waitAgain(c.inv.Version, time.Time{}); return nil }
	if moved, err := w.cont.begin(clzCtx(t), clzTenant, w.about(), investigations.CauseDeadline, ""); err != nil || !moved { // a trigger's own, which ended
		t.Fatal(moved, err)
	}
	w.cont.wg.Wait()
	w.move("WAITING", "EVALUATING", 7)
	w.cont.resume(clzCtx(t))
	w.cont.wg.Wait()
	if n := len(w.runner.made()); n != 1 {
		t.Errorf("%d evaluations; want the trigger's own alone", n)
	}
}

// EC-E16: the Record comes first: without its event the row does not move and no trigger is kept.
func TestOUT04WithoutItsRecordEventNothingMoves(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	st := w.in.rec.stores[clzTenant]
	st.Appender = brokenAppender(st.Appender)
	if moved, err := w.cont.begin(clzCtx(t), clzTenant, w.about(), investigations.CauseDeadline, ""); moved || err == nil {
		t.Errorf("moved %v, %v", moved, err)
	}
	w.cont.wg.Wait()
	if w.state() != "WAITING" || w.triggers() != "" || len(w.runner.made()) != 0 || len(w.cont.slots) != 0 {
		t.Errorf("state %s, triggers %s, %d places held", w.state(), w.triggers(), len(w.cont.slots))
	}
}

// An investigation that waits again has the time of its new wait, never of the one before; one whose time nothing named has nothing due, and a start of the process says so.
func TestOUT04EachWaitHasItsOwnTime(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waitsUntil(w.clk.Now().Add(-time.Minute))
	next := w.clk.Now().Add(time.Hour).Truncate(time.Second)
	w.runner.then = func(c wtCall) error { w.waitAgain(c.inv.Version, next); return nil }
	if applied, err := w.lapses.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || !applied.Applied {
		t.Fatalf("applied %+v, %v", applied, err)
	}
	w.cont.wg.Wait()
	if got, err := w.lapses.NextLapse(clzCtx(t), clzTenant, resInv); err != nil || got.Action != waitDue || !got.DueAt.Equal(next) || w.state() != "WAITING" {
		t.Errorf("due %+v, %v in %s; want %v", got, err, w.state(), next)
	}
	w.move("WAITING", "EVALUATING", 5)
	w.move("EVALUATING", "WAITING", 6) // with no time
	if got, err := w.lapses.NextLapse(clzCtx(t), clzTenant, resInv); err != nil || got.Action != "" {
		t.Errorf("due %+v, %v; want nothing: the time of an earlier wait is not this one's", got, err)
	}
	var said strings.Builder
	w.lapses.log = slog.New(slog.NewTextHandler(&said, nil))
	w.lapses.bound = time.Minute
	w.lapses.rearmWaits(clzCtx(t))
	if !strings.Contains(said.String(), "part=wait_without_a_time") {
		t.Errorf("the start said %q", said.String())
	}
}
