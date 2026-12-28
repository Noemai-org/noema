package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// worker_run.go: starting and stopping the core's Temporal worker (STM-04 slice 2; card status/STM-04.md; REQ-EXE-006, INV-30, AGENT-16). The connection is a seam, so the order of events is
// tested without a server; worker_dial.go is the real connection. Nothing here reads an address or a file into an error text.

// ErrWorkerNotStarted marks a worker that was not started. The reason stays reachable with errors.Is and errors.As and is never part of the text (an address, a path or a server's
// answer must not reach a log through it).
var ErrWorkerNotStarted = errors.New("worker: the Temporal worker was not started")

type startError struct{ cause error }

func (e *startError) Error() string   { return ErrWorkerNotStarted.Error() }
func (e *startError) Unwrap() []error { return []error{ErrWorkerNotStarted, e.cause} }

func notStarted(cause error) error { return &startError{cause: cause} }

// temporalWorker is the part of a Temporal worker this process uses.
type temporalWorker interface {
	registry
	Start() error
	Stop()
}

// Connection is one connection to Temporal: it makes a worker for a task queue and closes.
type Connection interface {
	NewWorker(taskQueue string) temporalWorker
	Close()
}

// RunningWorker is a started worker and its connection. Stop is safe to call more than once. gate, when set, is the door of the worker's activities (wire_worker.go, EXE-19).
type RunningWorker struct {
	once    sync.Once
	drained sync.Once // the worker's own stop, run once by a drain or by Stop (A2278)
	stopped atomic.Bool
	w       temporalWorker
	c       Connection
	gate    *activityGate
	log     *slog.Logger // optional: where a drain that ended by its limit is reported (A1984)
	stopErr error
}

// Stop stops the worker and closes the connection, once. With a gate it first refuses every new activity (ErrWorkerStopping) and waits for those in flight for at most the drain bound
// (REQ-EXE-006, INV-07, AGENT-08); it returns ErrWorkerDrainTimeout when the bound passed with one still running, and the worker is stopped all the same.
func (r *RunningWorker) Stop() error {
	if r == nil {
		return nil
	}
	r.once.Do(func() {
		r.stopWorker()
		r.c.Close()
	})
	return r.stopErr
}

// plug gives the worker the process's clock, which times its drain, and the redacting logger, before anything can stop it. It is safe on no worker.
func (r *RunningWorker) plug(clk clock.Clock, l *slog.Logger) {
	if r == nil {
		return
	}
	r.log = l
	if r.gate != nil {
		r.gate.clk = clk
	}
}

// reportDrain logs a drain that ended by its time limit and not because the work finished (A1984). It names the setting and holds no value (AGENT-13); the work's own outcome is what its
// Record says (INV-07). It runs before the worker is stopped, so a stop that hangs does not lose the line.
func (r *RunningWorker) reportDrain() {
	if r.log != nil && errors.Is(r.stopErr, ErrWorkerDrainTimeout) {
		r.log.Warn("the worker's shutdown drain ended by its time limit with an activity still running", "setting", envWorkerShutdownDrain)
	}
}

// stopWorker stops the worker once, by a drain on a signal or by Stop, whichever comes first. With a gate it first refuses every new activity (ErrWorkerStopping) and waits for those in
// flight for at most the drain bound (REQ-EXE-006, INV-07, AGENT-08); the worker then polls for no new work, and the SDK waits for the work still in flight for WorkerStopTimeout
// (workerOptions) before it cancels what is left. The connection is not closed here.
func (r *RunningWorker) stopWorker() {
	r.drained.Do(func() {
		r.stopped.Store(true)
		if r.gate != nil {
			r.stopErr = r.gate.shut()
			r.reportDrain()
		}
		r.w.Stop()
	})
}

// drainOnStop drains the worker when ctx ends, that is on a stop signal (A2278): from that moment it takes no new work, while the server still finishes its requests, and the work in
// flight has the SDK's WorkerStopTimeout to reach a recorded state. The connection stays open until the process closes, so a request still being served can start its workflow. wait
// returns once the drain is done, or bound after the signal, whichever is first; it returns at once when there was no signal (a fatal error closes the process as before) or no worker.
// Work still unfinished is left to recovery, which reads the target and never sends again (INV-07).
func drainOnStop(ctx context.Context, rw *RunningWorker, bound time.Duration) (wait func()) {
	if rw == nil {
		return func() {}
	}
	signalled, done := make(chan struct{}), make(chan struct{})
	go func() {
		<-ctx.Done()
		close(signalled)
		rw.stopWorker()
		close(done)
	}()
	return func() {
		select {
		case <-signalled:
		default:
			return
		}
		t := time.NewTimer(bound)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
		}
	}
}

// startWorker dials, makes the worker for the configured task queue, registers exactly what `workflows` declares and starts it. Anything it cannot run (no configuration, no activities,
// no dialer, a context with no deadline) is refused before a dial; a worker that does not start closes the connection it opened.
func startWorker(ctx context.Context, cfg *WorkerConfig, dial func(context.Context, *WorkerConfig) (Connection, error), acts *workflows.EscalateActivities, more ...func(registry)) (*RunningWorker, error) {
	if cfg == nil || acts == nil || dial == nil {
		return nil, notStarted(errors.New("a part is missing"))
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, notStarted(errors.New("the context needs a deadline"))
	}
	conn, err := dial(ctx, cfg)
	if err != nil {
		return nil, notStarted(fmt.Errorf("dial: %w", err))
	}
	w := conn.NewWorker(cfg.TaskQueue)
	registerWorker(w, acts, more...)
	if err := w.Start(); err != nil {
		conn.Close()
		return nil, notStarted(fmt.Errorf("start: %w", err))
	}
	return &RunningWorker{w: w, c: conn}, nil
}

// fataler is the optional part of a Connection that reports a worker that died on its own (worker_dial.go; REQ-OPS-003, AGENT-07).
type fataler interface {
	Fatal() <-chan error
	Ready() bool
}

// Fatal delivers, once, the error that stopped the worker on its own. main selects on it and exits non-zero so Compose restarts the process (A442, interim, relayed, not yet
// committed). A connection with no fatal hook, or a nil handle, never delivers (a nil channel blocks).
func (r *RunningWorker) Fatal() <-chan error {
	if r == nil {
		return nil
	}
	if f, ok := r.c.(fataler); ok {
		return f.Fatal()
	}
	return nil
}

// Ready is false for no worker, a stopped worker and a worker that died on its own.
func (r *RunningWorker) Ready() bool {
	if r == nil || r.stopped.Load() {
		return false
	}
	if f, ok := r.c.(fataler); ok {
		return f.Ready()
	}
	return true
}

// Check is the readiness of the worker alone: it names `worker` when it is down.
func (r *RunningWorker) Check() (bool, string) {
	if !r.Ready() {
		return false, "worker is not running"
	}
	return true, ""
}

// withWorker adds the worker to a readiness check: the first reason of next wins, then the worker's. There is no degraded mode (A442).
func withWorker(next readiness, r *RunningWorker) readiness {
	return func() (bool, string) {
		if ok, reason := next(); !ok {
			return false, reason
		}
		return r.Check()
	}
}

// workflowClient is the Temporal client of the worker's connection, for starting a workflow; nil when the connection is not the SDK's (a test's), and then nothing is started.
func (r *RunningWorker) workflowClient() workflowClient {
	if r == nil {
		return nil
	}
	if c, ok := r.c.(sdkConnection); ok && c.c != nil {
		return c.c
	}
	return nil
}
