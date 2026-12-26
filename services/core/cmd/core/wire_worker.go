package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// wire_worker.go: the worker's lane of the composition (STM-04; REQ-VER-004, REQ-EXE-006, REQ-EXE-005; INV-30, INV-07, AGENT-08, AGENT-16). The activity gate and the bounded ports
// put every activity of the live worker (buildComposedWorkerWith) behind one deadline, one drain and one refusal after Stop (EXE-19). It builds no port: the Controller behind the Executor, the case adapter behind the Reader and Trust behind
// the Issuer are made elsewhere and handed in. The workflows do no I/O (INV-30): every effect is one of these three ports, and a write activity is never retried by Temporal (D8).

// activityGate is the door of a worker's activities (REQ-EXE-006, INV-07, AGENT-08): every call enters and leaves it, no call enters once it is shut (ErrWorkerStopping), and shut
// waits for the calls inside for at most the drain bound (NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS, no default, AGENT-16). A call that is still inside then is ended through its context: the
// process is about to close the pools it records with, so it must not send a write it could no longer record. What it had sent is unknown and is read back (INV-07), never sent again.
// The live worker (buildComposedWorkerWith) holds it.
type activityGate struct {
	drain time.Duration
	clk   clock.Clock // times the drain

	mu       sync.Mutex
	stopping bool // guarded by mu: no activity starts once set
	running  int  // guarded by mu: the calls inside
	inflight sync.WaitGroup

	over   context.Context // ends when the drain gave up
	giveUp context.CancelCauseFunc
}

// newActivityGate is the one way a gate is made: without a clock its stop would panic, and without a positive drain bound it would wait for nothing (REQ-EXE-006, INV-16, AGENT-16).
func newActivityGate(drain time.Duration, clk clock.Clock) (*activityGate, error) {
	if clk == nil || drain <= 0 {
		return nil, errors.New("cmd/core: the worker's activity gate needs a clock and a positive drain bound")
	}
	over, giveUp := context.WithCancelCause(context.Background())
	return &activityGate{drain: drain, clk: clk, over: over, giveUp: giveUp}, nil
}

// enter registers one activity call. After the gate was shut it refuses (ErrWorkerStopping): nothing is written while the worker goes down. The returned func ends the call.
func (g *activityGate) enter() (func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopping {
		return nil, ErrWorkerStopping
	}
	g.running++
	g.inflight.Add(1)
	return g.leave, nil
}

func (g *activityGate) leave() {
	g.mu.Lock()
	g.running--
	g.mu.Unlock()
	g.inflight.Done()
}

// drainTimeout is ErrWorkerDrainTimeout with the number of calls that were ended.
type drainTimeout struct{ ended int }

func (drainTimeout) Error() string { return ErrWorkerDrainTimeout.Error() }
func (drainTimeout) Unwrap() error { return ErrWorkerDrainTimeout }

// shut refuses every later call and waits for the calls inside for at most the drain bound. When the bound passes with a call still inside it ends that call's context and returns
// ErrWorkerDrainTimeout; it does not wait for the call to leave.
func (g *activityGate) shut() error {
	g.mu.Lock()
	g.stopping = true
	g.mu.Unlock()
	idle := make(chan struct{})
	go func() { g.inflight.Wait(); close(idle) }()
	select {
	case <-idle:
		return nil
	case <-g.clk.After(g.drain):
		g.mu.Lock()
		n := g.running
		g.mu.Unlock()
		if n == 0 { // the last call left as the limit passed
			return nil
		}
		g.giveUp(ErrWorkerDrainTimeout)
		return drainTimeout{ended: n}
	}
}

// activityBound puts one activity port call behind the gate and under one deadline: the configured activity timeout (a context deadline on every call, AGENT-16; no default). It adds
// nothing else but the end the gate gives a call when its drain gave up, and a call is made once.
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
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	defer context.AfterFunc(b.g.over, func() { end(context.Cause(b.g.over)) })()
	ctx, cancel := context.WithTimeout(ctx, b.d)
	defer cancel()
	return f(ctx)
}

// handoff returns a with every port that is set behind the bound; a port that is not set stays unset, so its activity keeps its own refusal.
func (b activityBound) handoff(a *workflows.HandoffActivities) *workflows.HandoffActivities {
	out := &workflows.HandoffActivities{}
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
	if a.Create != nil {
		out.Create = boundedCreate{a.Create, b}
	}
	return out
}

// lapses returns a (the activities of AMB-05's timer) with its ports behind the bound, as handoff does.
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
	case *workflows.HandoffActivities:
		r.registry.RegisterActivity(r.b.handoff(v))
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
// Each func of more runs twice, first over noRegistry: it must register and do nothing else.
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

type boundedCreate struct {
	p workflows.CreateGrantIssuer
	b activityBound
}

func (b boundedCreate) IssueCreateGrant(ctx context.Context, req workflows.RouteGrantRequest) (id string, err error) {
	err = b.b.call(ctx, func(ctx context.Context) (e error) { id, e = b.p.IssueCreateGrant(ctx, req); return e })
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
