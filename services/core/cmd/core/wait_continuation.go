package main

import (
	"context"

	"errors"

	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var (
	errWaitBusy     = errors.New("cmd/core: every place for a fresh evaluation is taken")
	errWaitShut     = errors.New("cmd/core: the fresh evaluations are shut down")
	errWaitSpent    = errors.New("cmd/core: the waiting investigation spent a grant")
	errWaitNoIntent = errors.New("cmd/core: the waiting investigation has no admitted intent")
)

const waitText = "wait"

type waitTimes interface {
	Until(ctx context.Context, tenantID, correlationID string) (time.Time, bool, error)
}

type waitContinuation struct {
	stores  *orchestratorRecorder
	times   map[string]waitTimes
	rows    slotanswer.ChainRows
	admit   orchestrator.Admissions
	runner  answerRunner
	machine *orchestrator.Machine
	clock   clock.Clock
	run     time.Duration
	failed  func(investigationID string, err error)

	slots chan struct{}
	base  context.Context
	mu    sync.Mutex
	shut  bool
	wg    sync.WaitGroup
}

func (c *waitContinuation) begin(ctx context.Context, tenantID string, a investigations.About, cause investigations.TriggerCause, noticeID string) (_ bool, _ error) {
	return
}

func (c *waitContinuation) place() (_ func(), _ error) { return }

func (c *waitContinuation) evaluate(tenantID string, a investigations.About, release func()) { return }

func (c *waitContinuation) continueRun(ctx context.Context, tenantID string, a investigations.About) (_ error) {
	return
}

func evaluationID(tenantID string, inv orchestrator.Investigation) (_ string) { return }

func (c *waitContinuation) spent(ctx context.Context, tenantID, correlationID string) (_ bool, _ error) {
	return
}

func (c *waitContinuation) resume(ctx context.Context) { return }

func (c *waitContinuation) resumeOne(ctx context.Context, tenant string, a investigations.About) (_ bool) {
	return
}

func (c *waitContinuation) tenants() (_ []string) { return }

func (c *waitContinuation) Shutdown() { return }

const waitGap = "waits: a waiting investigation is not evaluated again"

func buildWaitContinuation(ctx context.Context, env Env, clk clock.Clock, c Components, rec *orchestratorRecorder, runner *orchestrator.WriteRunner, failed func(string, error)) (_ *waitContinuation, _ []string, _ error) {
	return
}

// waitDue is the action the timer names for a wait whose time has come.
const waitDue = "REEVALUATE"

func (c *waitContinuation) expire(context.Context, string, string) (_ bool, _ error) { return }
