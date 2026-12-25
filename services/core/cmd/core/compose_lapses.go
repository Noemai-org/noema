package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse/pgread"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// compose_lapses.go runs the timer of a question that waits for its answer (AMB-05; REQ-AMB-006, REQ-EXE-006; INV-12, INV-30, AGENT-16): it is registered on the core's one worker, started when an
// investigation begins to wait, and started again for every waiting investigation when the process starts (restart is the trigger, as for recovery, A476). Postgres is the authority: the timer
// only asks, and an answer applies what is due before it is taken (CatchUp), so a timer that was lost never lets an answer through that came too late.

var (
	errNoLapses        = errors.New("cmd/core: the tenant has no clarification timer")
	errLapsesUnsettled = errors.New("cmd/core: the investigation still has a lapse due after every one was applied")
)

// lapseKinds is how many lapses one wait can have: its options expire, it goes dormant, it expires.
const lapseKinds = 3

// tenantLapses reads and applies the lapses of one tenant, with that tenant's own logins.
type tenantLapses struct {
	reader pgread.Reader
	writer investigations.Lapses
}

// clarificationLapses is the timer's ports for every tenant, and its start. A tenant without parts is refused, never given another's (INV-12).
type clarificationLapses struct {
	tenants map[string]tenantLapses
	clock   clock.Clock
	log     *slog.Logger
	repeats func(tenantID, intentNode string) int // the packs' numbers of repeats (wait_repeats.go)
	waits   *waitContinuation                     // the waits for a time (wait_timer.go); nil when they are not built

	mu     sync.Mutex
	client workflowClient
	worker *WorkerConfig
	bound  time.Duration // of one start and of the read before it
	cancel context.CancelFunc
	done   chan struct{}
}

var (
	_ workflows.LapseReader  = (*clarificationLapses)(nil)
	_ workflows.LapseApplier = (*clarificationLapses)(nil)
)

// buildLapses builds the timer's parts for the tenants that have a store and a Record login, and has the Recorder report each investigation that begins to wait. The times are the pack's own
// (A803); a tenant whose packs state none has no timer, asks no question either (A814), and is named by a count in the log.
func buildLapses(clk clock.Clock, clar clarificationsIn, rec *orchestratorRecorder) (*clarificationLapses, error) {
	table, err := orchestrator.LoadTable()
	if err != nil {
		return nil, err
	}
	quiet := clar
	quiet.Logger = nil // the question's and the options' own reads have said which lifetime is missing
	options, dormancy, expiry := lifetimes(quiet, optionsLifeOf), lifetimes(quiet, dormancyOf), lifetimes(quiet, lifetimeOf)
	rules := lapseRules(options, dormancy, expiry)
	l := &clarificationLapses{tenants: map[string]tenantLapses{}, clock: clk, log: clar.Logger, repeats: repeatLimits(clar)}
	without := 0
	for tenant, store := range rec.stores {
		if !hasTimes(clar.Router, rules, tenant) {
			without++
			continue
		}
		reader := pgread.Reader{Investigations: store.Pool, Rules: rules, Record: func(tenantID string) chain.Queryer {
			db, err := clar.Records.For(tenantID)
			if err != nil {
				return nil
			}
			q, _ := db.(chain.Queryer)
			return q
		}}
		l.tenants[tenant] = tenantLapses{reader: reader, writer: investigations.Lapses{Store: store, Machine: &orchestrator.Machine{Table: table}, Facts: reader, Rules: rules, Clock: clk}}
	}
	if without > 0 && l.log != nil {
		l.log.Warn("clarification timer not built for a tenant: its packs state no usable times", "tenants", without)
	}
	rec.waits = l.Waits
	return l, nil
}

// lapseRules gives the three times of the pack that declares the intent, and the shortest of the tenant's packs for an intent no pack declares (A1972).
func lapseRules(options, dormancy, expiry lifetimeFor) lapse.Rules {
	return func(ctx context.Context, tenantID, intentNode string) (lapse.Config, error) {
		o, oerr := options(ctx, tenantID, intentNode)
		d, derr := dormancy(ctx, tenantID, intentNode)
		e, eerr := expiry(ctx, tenantID, intentNode)
		if err := errors.Join(oerr, derr, eerr); err != nil {
			return lapse.Config{}, err
		}
		return lapse.New(o, d, e)
	}
}

// hasTimes says whether at least one pack of the tenant states usable times. A tenant with none has no timer. An intent whose own pack states none is refused when it is asked for.
func hasTimes(router *packRouter, rules lapse.Rules, tenant string) bool {
	nodes := []string{""}
	if router != nil {
		for node := range router.tenants[tenant].nodes {
			nodes = append(nodes, node)
		}
	}
	return slices.ContainsFunc(nodes, func(node string) bool {
		_, err := rules(context.Background(), tenant, node)
		return err == nil
	})
}

// dormancyOf reads `clarification_dormancy_ms` of the pack's trust limits (REQ-AMB-006); no number is held here (AGENT-16).
func dormancyOf(v packload.Pack) (time.Duration, error) {
	limits, _, err := trustLimitsOf(v)
	if err != nil {
		return 0, err
	}
	ms, err := limits.ClarificationDormancyMS()
	if err != nil || ms <= 0 {
		return 0, errNoLifetime
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// nextQuestionLapse is the next lapse of a question that waits.
func (l *clarificationLapses) nextQuestionLapse(ctx context.Context, tenantID, investigationID string) (workflows.LapseDue, error) {
	t, ok := l.tenants[tenantID]
	if !ok {
		return workflows.LapseDue{}, errNoLapses
	}
	return t.reader.NextLapse(ctx, tenantID, investigationID)
}

// applyQuestionLapse applies one.
func (l *clarificationLapses) applyQuestionLapse(ctx context.Context, tenantID, investigationID, action string) (workflows.LapseApplied, error) {
	t, ok := l.tenants[tenantID]
	if !ok {
		return workflows.LapseApplied{}, errNoLapses
	}
	applied, err := t.writer.Apply(ctx, tenantID, investigationID, lapse.Action(action))
	return workflows.LapseApplied{Action: action, Applied: applied}, err
}

// CatchUp applies every lapse of the investigation that is due now, in order. An answer calls it first, so what the answer finds is the same whether the timer ran, is late or was lost.
func (l *clarificationLapses) CatchUp(ctx context.Context, tenantID, investigationID string) error {
	for range lapseKinds + 1 {
		due, err := l.nextQuestionLapse(ctx, tenantID, investigationID)
		if err != nil {
			return err
		}
		if due.Action == "" || due.DueAt.After(l.clock.Now()) {
			return nil
		}
		if _, err := l.applyQuestionLapse(ctx, tenantID, investigationID, due.Action); err != nil {
			return err
		}
	}
	return errLapsesUnsettled
}

// register registers the timer's workflow and its two activities on the worker.
func (l *clarificationLapses) register(r registry) {
	r.RegisterWorkflowWithOptions(workflows.ClarificationLapse, workflow.RegisterOptions{Name: workflows.LapseWorkflowName})
	r.RegisterActivity(&workflows.LapseActivities{Reader: l, Applier: l})
}

// lapseWorkflowID names the timer of one wait: the investigation and the version its row has. A second start of the same wait finds the first; a later wait has its own timer, because the one
// before may be asleep until a time that is no longer the next.
func lapseWorkflowID(tenantID, investigationID string, version int64) string {
	return "lapse_" + tenantID + "_" + investigationID + "_" + strconv.FormatInt(version, 10)
}

// lapseRounds bounds the rounds of one timer: every lapse of every question an investigation can ask about a slot, and as many again for a lapse Postgres did not apply at the first asking.
const lapseRounds = 2 * lapseKinds * (ceilings.MaxClarificationRounds + 1)

// Waits starts the timer of an investigation that began to wait. A start that fails is logged and nothing else: the wait is on the Record, the next start of the process starts the timer again
// and an answer applies what is due. The caller's cancel does not stop it, its own bound does.
func (l *clarificationLapses) Waits(ctx context.Context, tenantID, investigationID string, version int64) {
	l.mu.Lock()
	c, w, bound := l.client, l.worker, l.bound
	l.mu.Unlock()
	if c == nil || w == nil {
		l.warn("no_worker")
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bound)
	defer cancel()
	_, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: lapseWorkflowID(tenantID, investigationID, version), TaskQueue: w.TaskQueue, WorkflowIDReusePolicy: enumspb.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE},
		workflows.LapseWorkflowName, workflows.LapseInput{TenantID: tenantID, InvestigationID: investigationID, ActivityTimeout: w.ActivityTimeout, MaxRounds: lapseRounds})
	if err != nil {
		l.warn("not_started")
	}
}

func (l *clarificationLapses) warn(part string) {
	if l.log != nil {
		l.log.Warn("clarification timer: an investigation waits without a timer until the next start or its answer", "part", part)
	}
}

// Start gives the timer its Temporal client and starts, in the background, a timer for every investigation that waits. bound limits each read and each start (the worker's own start timeout).
func (l *clarificationLapses) Start(ctx context.Context, c workflowClient, w *WorkerConfig, bound time.Duration) {
	if l == nil || c == nil || w == nil || bound <= 0 {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done != nil {
		cancel()
		return
	}
	l.client, l.worker, l.bound, l.cancel, l.done = c, w, bound, cancel, make(chan struct{})
	go l.rearm(ctx, l.done)
}

func (l *clarificationLapses) rearm(ctx context.Context, done chan struct{}) {
	defer close(done)
	for tenant, t := range l.tenants {
		rctx, cancel := context.WithTimeout(ctx, l.bound)
		rows, err := t.reader.WaitingAt(rctx, tenant)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				l.warn("waiting_not_read")
			}
			continue
		}
		for _, r := range rows {
			if ctx.Err() != nil {
				return
			}
			l.Waits(ctx, tenant, r.InvestigationID, r.Version)
		}
	}
	l.rearmWaits(ctx)
}

// Stop ends the start-up pass and waits for it, so no pool closes under it. It is safe on nil, with no start, and more than once.
func (l *clarificationLapses) Stop() {
	if l == nil {
		return
	}
	l.mu.Lock()
	cancel, done := l.cancel, l.done
	l.mu.Unlock()
	if done != nil {
		cancel()
		<-done
	}
}

// lapsesOf is the timer of the composed messages route and what it adds to the worker; nil and nothing without a route.
func lapsesOf(c Components) (*clarificationLapses, []func(registry)) {
	if c.Messages == nil || c.Messages.lapses == nil {
		return nil, nil
	}
	return c.Messages.lapses, []func(registry){c.Messages.lapses.register}
}

// startLapses starts the timers over the worker's own connection. With no worker there is none to start, and /readyz names the worker.
func startLapses(ctx context.Context, env Env, l *clarificationLapses, rw *RunningWorker) error {
	wc := rw.workflowClient()
	if l == nil || wc == nil {
		return nil
	}
	w, err := LoadWorkerConfig(env)
	if err != nil {
		return err
	}
	bound, err := readStartTimeout(env)
	if err != nil {
		return err
	}
	l.Start(ctx, wc, w, bound)
	return nil
}
