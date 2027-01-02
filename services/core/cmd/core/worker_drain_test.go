package main

// A2278 (drain on stop; REQ-EXE-006, INV-07, INV-30, AGENT-16): on a stop signal the worker takes no new work at once and waits for the work in flight to reach a recorded state, for
// the existing shutdownTimeout and no new value. What is still unfinished then is cancelled and left to recovery, which reads the target and never sends again: that half is proven at
// every crash point and fault by execution/controller/crash_test.go (TestExactlyOneEffectForEveryCrashPointAndEveryFault, TestTheSweeperNeverRedispatches). Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// a2278Worker is a worker with one activity in flight: Stop returns only when that activity reaches a recorded state (release), or never.
type a2278Worker struct {
	mu       sync.Mutex
	stops    int
	stopping chan struct{}
	release  chan struct{}
}

func (w *a2278Worker) RegisterWorkflowWithOptions(any, workflow.RegisterOptions) {}
func (w *a2278Worker) RegisterActivity(any)                                      {}
func (w *a2278Worker) Start() error                                              { return nil }
func (w *a2278Worker) Stop() {
	w.mu.Lock()
	w.stops++
	w.mu.Unlock()
	close(w.stopping)
	<-w.release
}

type a2278Conn struct {
	mu     sync.Mutex
	closes int
}

func (c *a2278Conn) NewWorker(string) temporalWorker { return nil }
func (c *a2278Conn) Close()                          { c.mu.Lock(); c.closes++; c.mu.Unlock() }
func (c *a2278Conn) closed() int                     { c.mu.Lock(); defer c.mu.Unlock(); return c.closes }

func newA2278Worker() (*RunningWorker, *a2278Worker, *a2278Conn) {
	w := &a2278Worker{stopping: make(chan struct{}), release: make(chan struct{})}
	c := &a2278Conn{}
	return &RunningWorker{w: w, c: c}, w, c
}

func TestA2278TheWorkerWaitsForWorkInFlightForTheExistingShutdownBound(t *testing.T) {
	if got := workerOptions(newFatalState()).WorkerStopTimeout; got != shutdownTimeout {
		t.Fatalf("the worker waits %v for work in flight on stop, want the existing shutdownTimeout %v (A2278: no new value)", got, shutdownTimeout)
	}
}

func TestA2278OnASignalTheWorkerStopsTakingWorkAtOnceAndKeepsItsConnectionUntilTheProcessCloses(t *testing.T) {
	rw, w, c := newA2278Worker()
	ctx, cancel := context.WithCancel(context.Background())
	wait := drainOnStop(ctx, rw, time.Minute)
	select {
	case <-w.stopping:
		t.Fatal("the worker was stopped before any signal")
	case <-time.After(20 * time.Millisecond):
	}
	cancel()
	select {
	case <-w.stopping: // it takes no new work from the moment of the signal, while the server still drains its requests
	case <-time.After(5 * time.Second):
		t.Fatal("the signal did not stop the worker")
	}
	if rw.Ready() {
		t.Fatal("a draining worker reads as ready")
	}
	done := make(chan struct{})
	go func() { wait(); close(done) }()
	select {
	case <-done:
		t.Fatal("the drain ended while the work in flight had not reached a recorded state")
	case <-time.After(20 * time.Millisecond):
	}
	if c.closed() != 0 {
		t.Fatal("the connection closed while work was in flight: a request still serving could not start its workflow")
	}
	close(w.release)
	<-done
	if c.closed() != 0 {
		t.Fatal("the drain closed the connection; the process closes it")
	}
	rw.Stop()
	rw.Stop()
	if c.closed() != 1 || w.stops != 1 {
		t.Fatalf("closes %d, worker stops %d: want the connection closed once and the worker stopped once", c.closed(), w.stops)
	}
}

func TestA2278AWorkerKilledMidDispatchDoesNotHoldTheExitPastTheBound(t *testing.T) {
	rw, w, _ := newA2278Worker()
	defer close(w.release)
	ctx, cancel := context.WithCancel(context.Background())
	const bound = 50 * time.Millisecond // the test's own bound; the process passes shutdownTimeout
	wait := drainOnStop(ctx, rw, bound)
	cancel()
	select {
	case <-w.stopping:
	case <-time.After(5 * time.Second):
		t.Fatal("the signal did not stop the worker")
	}
	returned := make(chan struct{})
	go func() { wait(); close(returned) }()
	select {
	case <-returned:
	case <-time.After(bound + 2*time.Second):
		t.Fatalf("the exit waited past the bound %v for an activity that never finished", bound)
	}
}

func TestA2278WithNoSignalTheDrainDoesNotStopTheWorker(t *testing.T) {
	rw, w, c := newA2278Worker()
	defer close(w.release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wait := drainOnStop(ctx, rw, time.Minute)
	wait() // a fatal error, not a signal: the process closes as before
	select {
	case <-w.stopping:
		t.Fatal("the worker was stopped with no signal")
	case <-time.After(20 * time.Millisecond):
	}
	if c.closed() != 0 || !rw.Ready() {
		t.Fatal("the worker changed with no signal")
	}
	drainOnStop(ctx, nil, time.Minute)() // no worker: nothing to drain
}

// With the worker's activity gate in place (main's EXE-19), a signal shuts the gate first: no new activity enters, and the SDK worker is stopped only once the work in flight has left
// the gate or its drain bound has passed. This is the merge of the drain on a signal (A2278) with the gate's drain (REQ-EXE-006, INV-07, AGENT-08).
func TestA2278OnASignalTheGateRefusesNewActivitiesAndTheWorkerStopsOnlyAfterTheWorkInFlightLeaves(t *testing.T) {
	rw, w, c := newA2278Worker()
	rw.gate = &activityGate{drain: time.Minute, clk: clock.System{}}
	leave, err := rw.gate.enter()
	if err != nil {
		t.Fatalf("an activity could not enter an open gate: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	wait := drainOnStop(ctx, rw, time.Minute)
	cancel()
	for i := 0; ; i++ {
		if i > 5_000_000 {
			t.Fatal("the signal did not shut the gate")
		}
		done, err := rw.gate.enter()
		if errors.Is(err, ErrWorkerStopping) {
			break
		}
		done()
		runtime.Gosched()
	}
	select {
	case <-w.stopping:
		t.Fatal("the worker was stopped while an activity was still inside the gate")
	default:
	}
	leave()
	select {
	case <-w.stopping:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker was not stopped after the work in flight left the gate")
	}
	close(w.release)
	wait()
	if c.closed() != 0 {
		t.Fatal("the drain closed the connection; the process closes it")
	}
	if err := rw.Stop(); err != nil {
		t.Fatalf("the drain ended by work leaving, yet Stop returned %v", err)
	}
	if c.closed() != 1 || w.stops != 1 {
		t.Fatalf("closes %d, worker stops %d: want one each", c.closed(), w.stops)
	}
}

// A signal that arrives just before the server returns must still be waited for: the wait reads the signal from the context, not from the drain's own goroutine, which may not have run yet.
func TestA2278AWaitAfterTheSignalWaitsForTheWorkEvenWhenTheDrainHasNotStartedYet(t *testing.T) {
	for i := 0; i < 300; i++ {
		rw, w, _ := newA2278Worker()
		ctx, cancel := context.WithCancel(context.Background())
		wait := drainOnStop(ctx, rw, time.Minute)
		cancel()
		returned := make(chan struct{})
		go func() { wait(); close(returned) }()
		select {
		case <-returned:
			t.Fatalf("round %d: wait returned with the work in flight (the worker had not finished stopping)", i)
		case <-time.After(2 * time.Millisecond):
		}
		close(w.release)
		select {
		case <-returned:
		case <-time.After(5 * time.Second):
			t.Fatalf("round %d: wait did not return once the work was recorded", i)
		}
	}
}
