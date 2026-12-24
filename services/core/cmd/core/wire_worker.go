package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/workflows"
)

// wire_worker.go: the worker's lane of the composition (STM-04; REQ-VER-004, REQ-EXE-006, REQ-EXE-005; INV-30, INV-07, AGENT-08, AGENT-16). buildWorker plugs the real ports of the
// workflows' activities into the worker of worker_run.go and answers readiness. It builds no port: the Controller behind the Executor, the case adapter behind the Reader and Trust behind
// the Issuer are made elsewhere and handed in. The workflows do no I/O (INV-30): every effect is one of these three ports, and a write activity is never retried by Temporal (D8).

// workerPorts are the real ports of the activities of `workflows` (EscalateActivities). All three are required: a worker with part of them would stop a case half way.
type workerPorts struct {
	Executor workflows.GrantExecutor
	Reader   workflows.CaseReader
	Issuer   workflows.RouteGrantIssuer
}

// activityGate is the door of a worker's activities (REQ-EXE-006, INV-07, AGENT-08): every call enters and leaves it, no call enters once it is shut (ErrWorkerStopping), and shut
// waits for the calls inside for at most the drain bound (NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS, no default, AGENT-16). The live worker (buildComposedWorkerWith) and buildWorker share it.
type activityGate struct {
	drain time.Duration

	mu       sync.Mutex
	stopping bool // guarded by mu: no activity starts once set
	inflight sync.WaitGroup
}

// enter registers one activity call. After the gate was shut it refuses (ErrWorkerStopping): nothing is written while the worker goes down. The returned func ends the call.
func (g *activityGate) enter() (func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopping {
		return nil, ErrWorkerStopping
	}
	g.inflight.Add(1)
	return g.inflight.Done, nil
}

// shut refuses every later call and waits for the calls inside for at most the drain bound. It returns ErrWorkerDrainTimeout when the bound passed with a call still running.
func (g *activityGate) shut() error {
	g.mu.Lock()
	g.stopping = true
	g.mu.Unlock()
	idle := make(chan struct{})
	go func() { g.inflight.Wait(); close(idle) }()
	ctx, cancel := context.WithTimeout(context.Background(), g.drain)
	defer cancel()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ErrWorkerDrainTimeout
	}
}

// workerHandle is a started worker. Readiness is true only while it runs: it turns false the moment Stop begins and when the worker dies on its own.
type workerHandle struct {
	rw   *RunningWorker
	gate *activityGate

	stopped  atomic.Bool
	died     atomic.Bool
	quit     chan struct{}
	stopOnce sync.Once
	stopErr  error
}

// Stop makes the worker not ready, waits for in-flight activities for at most the drain bound, then stops the worker and closes its connection, once. It returns
// ErrWorkerDrainTimeout when the bound passed with an activity still running (the worker is stopped all the same). Safe on nil and to call more than once.
func (h *workerHandle) Stop() error {
	if h == nil {
		return nil
	}
	h.stopOnce.Do(func() {
		h.stopped.Store(true)
		close(h.quit)
		h.stopErr = h.gate.shut()
		h.rw.Stop()
	})
	return h.stopErr
}

// watch marks the worker dead when its connection reports a fatal error, until Stop begins.
func (h *workerHandle) watch(c <-chan error) {
	select {
	case <-c:
		if !h.stopped.Load() {
			h.died.Store(true)
		}
	case <-h.quit:
	}
}

// Readiness is the /readyz check of the worker: not ready when there is no worker (none configured, or it did not start), when it has stopped or when it died on its own. The reason
// names the worker and never carries a cause.
func (h *workerHandle) Readiness() readiness {
	return func() (bool, string) {
		switch {
		case h == nil:
			return false, "worker is not running"
		case h.stopped.Load():
			return false, "worker has stopped"
		case h.died.Load():
			return false, "worker has died"
		}
		return true, ""
	}
}

// buildWorker reads the Temporal settings, binds a deadline of NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS to each port call and starts the worker. With none of the settings it returns no worker
// and no error. With some, a missing port, or any wrong (the drain bound NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS included), it returns an error that names it and dials nothing; a worker
// that does not start leaves no handle and no connection. The context must carry a deadline (startWorker refuses it otherwise).
func buildWorker(ctx context.Context, env Env, ports workerPorts, dial func(context.Context, *WorkerConfig) (Connection, error)) (*workerHandle, error) {
	cfg, err := LoadWorkerConfig(env)
	if err != nil || cfg == nil {
		return nil, err
	}
	drainMS, err := strconv.ParseInt(env.Getenv(envWorkerShutdownDrain), 10, 64)
	if err != nil || drainMS <= 0 || drainMS > int64(1<<31) {
		return nil, fmt.Errorf("cmd/core: %s: a positive whole number of milliseconds is required", envWorkerShutdownDrain)
	}
	switch {
	case ports.Executor == nil:
		return nil, errors.New("cmd/core: the worker needs the executor port for its activities")
	case ports.Reader == nil:
		return nil, errors.New("cmd/core: the worker needs the reader port for its activities")
	case ports.Issuer == nil:
		return nil, errors.New("cmd/core: the worker needs the issuer port for its activities")
	}
	h := &workerHandle{gate: &activityGate{drain: time.Duration(drainMS) * time.Millisecond}, quit: make(chan struct{})}
	acts := activityBound{h.gate, cfg.ActivityTimeout}.escalate(&workflows.EscalateActivities{Executor: ports.Executor, Reader: ports.Reader, Issuer: ports.Issuer})
	rw, err := startWorker(ctx, cfg, dial, acts)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %w", err)
	}
	h.rw = rw
	if fr, ok := rw.c.(fatalReporter); ok {
		go h.watch(fr.Fatal())
	}
	return h, nil
}

// activityBound puts one activity port call behind the gate and under one deadline: the configured activity timeout (a context deadline on every call, AGENT-16; no default). It adds
// nothing else, and a call is made once.
type activityBound struct {
	g *activityGate
	d time.Duration
}

func (b activityBound) call(ctx context.Context, f func(context.Context) error) error {
	done, err := b.g.enter()
	if err != nil {
		return err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, b.d)
	defer cancel()
	return f(ctx)
}

// escalate returns a with every port that is set behind the bound; a port that is not set stays unset, so its activity keeps its own refusal.
func (b activityBound) escalate(a *workflows.EscalateActivities) *workflows.EscalateActivities {
	out := &workflows.EscalateActivities{}
	if a.Executor != nil {
		out.Executor = boundedExecutor{a.Executor, b}
	}
	if a.Reader != nil {
		out.Reader = boundedReader{a.Reader, b}
	}
	if a.Issuer != nil {
		out.Issuer = boundedIssuer{a.Issuer, b}
	}
	if a.Evidence != nil {
		out.Evidence = boundedEvidence{a.Evidence, b}
	}
	if a.Verifier != nil {
		out.Verifier = boundedVerifier{a.Verifier, b}
	}
	if a.Ends != nil {
		out.Ends = boundedEnds{a.Ends, b}
	}
	return out
}

// lapses returns a (the activities of AMB-05's timer) with its ports behind the bound, as escalate does.
func (b activityBound) lapses(a *workflows.LapseActivities) *workflows.LapseActivities {
	out := &workflows.LapseActivities{}
	if a.Reader != nil {
		out.Reader = boundedLapseReader{a.Reader, b}
	}
	if a.Applier != nil {
		out.Applier = boundedLapseApplier{a.Applier, b}
	}
	return out
}

// gatedRegistry registers what the composition adds to the worker with every activity port behind the bound. An activities value of a type it does not know is not registered and is
// named in unknown: buildComposedWorkerWith registers through it once over noRegistry before the dial, and refuses the worker when anything is named.
type gatedRegistry struct {
	registry
	b       activityBound
	unknown *[]string
}

func (r gatedRegistry) RegisterActivity(a any) {
	switch v := a.(type) {
	case *workflows.EscalateActivities:
		r.registry.RegisterActivity(r.b.escalate(v))
	case *workflows.LapseActivities:
		r.registry.RegisterActivity(r.b.lapses(v))
	default:
		*r.unknown = append(*r.unknown, fmt.Sprintf("%T", a))
	}
}

// noRegistry registers nothing: the dry run of gatedRegistry before a dial.
type noRegistry struct{}

func (noRegistry) RegisterWorkflowWithOptions(any, workflow.RegisterOptions) {}
func (noRegistry) RegisterActivity(any)                                      {}

// gatedRegistrations is more with every registration through gatedRegistry. It refuses, before any dial, an activities value the bound does not know.
func gatedRegistrations(b activityBound, more []func(registry)) ([]func(registry), error) {
	var unknown []string
	for _, m := range more {
		m(gatedRegistry{registry: noRegistry{}, b: b, unknown: &unknown})
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("cmd/core: the worker registers activities that no deadline or drain bounds: %s", strings.Join(unknown, ", "))
	}
	out := make([]func(registry), 0, len(more))
	for _, m := range more {
		out = append(out, func(r registry) { m(gatedRegistry{registry: r, b: b, unknown: &unknown}) })
	}
	return out, nil
}

// The bounded ports: each call through activityBound.call.
type boundedExecutor struct {
	p workflows.GrantExecutor
	b activityBound
}

func (b boundedExecutor) ExecuteGrant(ctx context.Context, tenantID, grantID string) (run workflows.GrantRun, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { run, e = b.p.ExecuteGrant(ctx, tenantID, grantID); return e })
	return run, err
}

type boundedReader struct {
	p workflows.CaseReader
	b activityBound
}

func (b boundedReader) ReadCaseByKey(ctx context.Context, tenantID, key string) (v workflows.CaseView, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { v, e = b.p.ReadCaseByKey(ctx, tenantID, key); return e })
	return v, err
}

type boundedIssuer struct {
	p workflows.RouteGrantIssuer
	b activityBound
}

func (b boundedIssuer) IssueRouteGrant(ctx context.Context, req workflows.RouteGrantRequest) (id string, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { id, e = b.p.IssueRouteGrant(ctx, req); return e })
	return id, err
}

type boundedEvidence struct {
	p workflows.EvidenceGrantIssuer
	b activityBound
}

func (b boundedEvidence) IssueEvidenceGrant(ctx context.Context, req workflows.RouteGrantRequest) (id string, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { id, e = b.p.IssueEvidenceGrant(ctx, req); return e })
	return id, err
}

type boundedVerifier struct {
	p workflows.GrantVerifier
	b activityBound
}

func (b boundedVerifier) VerifyGrant(ctx context.Context, req workflows.VerifyRequest) (verdict string, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { verdict, e = b.p.VerifyGrant(ctx, req); return e })
	return verdict, err
}

type boundedEnds struct {
	p workflows.InvestigationEnds
	b activityBound
}

func (b boundedEnds) EndEscalation(ctx context.Context, req workflows.EndRequest) (moved bool, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { moved, e = b.p.EndEscalation(ctx, req); return e })
	return moved, err
}

type boundedLapseReader struct {
	p workflows.LapseReader
	b activityBound
}

func (b boundedLapseReader) NextLapse(ctx context.Context, tenantID, investigationID string) (due workflows.LapseDue, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { due, e = b.p.NextLapse(ctx, tenantID, investigationID); return e })
	return due, err
}

type boundedLapseApplier struct {
	p workflows.LapseApplier
	b activityBound
}

func (b boundedLapseApplier) ApplyLapse(ctx context.Context, tenantID, investigationID, action string) (applied workflows.LapseApplied, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) {
		applied, e = b.p.ApplyLapse(ctx, tenantID, investigationID, action)
		return e
	})
	return applied, err
}
