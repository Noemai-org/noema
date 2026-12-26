package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/orchestrator/recovery"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// wait_continuation.go ends a wait without a person (OUT-04; REQ-RES-005, REQ-API-008, REQ-STM-001; INV-07, INV-12, INV-30): an investigation that is WAITING is evaluated afresh when a notice names its
// subject or when the time its decision named has come. Neither says what the answer is: every source is read again and Trust decides on that reading alone. The run is the investigation's own recorded
// session, never the notice's. An investigation that spent a grant is not one of these: a person or recovery has it.

var (
	errWaitBusy     = errors.New("cmd/core: every place for a fresh evaluation is taken")
	errWaitShut     = errors.New("cmd/core: the fresh evaluations are shut down")
	errWaitSpent    = errors.New("cmd/core: the waiting investigation spent a grant")
	errWaitNoIntent = errors.New("cmd/core: the waiting investigation has no admitted intent")
)

// waitText is the turn text of a fresh evaluation: the runner requires one and never reads it.
const waitText = "wait"

// waitContinuation moves a waiting investigation and runs its evaluation, at most cap(slots) at once.
type waitContinuation struct {
	stores  *orchestratorRecorder
	rows    slotanswer.ChainRows
	admit   orchestrator.Admissions
	runner  answerRunner
	machine *orchestrator.Machine
	clock   clock.Clock
	run     time.Duration
	failed  func(investigationID string, err error)
	log     *slog.Logger                                                               // says which evaluations are run again; nil says nothing
	rearm   func(ctx context.Context, tenantID, investigationID string, version int64) // starts the timer of a wait; nil starts none

	decider  orchestrator.FailureDecider // Trust, for an evaluation whose last repeat failed (wait_failed.go)
	handoffs handoffStarter

	repeats func(tenantID, intentNode string) int // how often the pack has a failed evaluation run again; 0, or nil, when it states no number (wait_repeats.go)

	slots chan struct{}
	base  context.Context
	mu    sync.Mutex
	shut  bool
	here  map[string]bool // the evaluations this process runs now, by investigation and version
	wg    sync.WaitGroup
}

// begin ends the wait and starts the evaluation. The place is taken first, so an investigation never leaves its wait with nothing to run it. moved is false, with no error, when something else moved the
// row first; one that spent a grant is errWaitSpent.
func (c *waitContinuation) begin(ctx context.Context, tenantID string, a investigations.About, cause investigations.TriggerCause, noticeID string) (moved bool, err error) {
	if a.IntentRef == "" {
		return false, errWaitNoIntent
	}
	store, err := c.stores.For(tenantID)
	if err != nil {
		return false, err
	}
	// Read before the move: a grant is spent only by a run, and a run moves the row, which the version refuses.
	spent, err := c.spent(ctx, tenantID, a.CorrelationID)
	if err != nil {
		return false, err
	}
	if spent {
		return false, errWaitSpent
	}
	release, err := c.place()
	if err != nil {
		return false, err
	}
	next, err := store.Trigger(ctx, tenantID, c.machine, a.Investigation, cause, noticeID, c.clock.Now())
	if err != nil {
		release()
		if errors.Is(err, orchestrator.ErrStaleVersion) {
			return false, nil
		}
		return false, err
	}
	a.Investigation = next
	go c.evaluate(tenantID, a, release)
	return true, nil
}

// place takes one of the places, or says that none is free. Its release is called once, when the evaluation has ended.
func (c *waitContinuation) place() (func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.shut {
		return nil, errWaitShut
	}
	select {
	case c.slots <- struct{}{}:
	default:
		return nil, errWaitBusy
	}
	c.wg.Add(1)
	return func() { <-c.slots; c.wg.Done() }, nil
}

func (c *waitContinuation) evaluate(tenantID string, a investigations.About, release func()) {
	defer release()
	key := evaluationKey(a)
	if !c.enter(key) {
		return
	}
	defer c.leave(key)
	err := c.runOnce(tenantID, a)
	if err == nil || errors.Is(err, orchestrator.ErrStaleVersion) {
		return
	}
	c.failed(a.Investigation.ID, err)
	c.giveUpAfterLast(tenantID, a)
}

func (c *waitContinuation) runOnce(tenantID string, a investigations.About) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("cmd/core: a fresh evaluation panicked") // the value is not kept: it can hold request data
		}
	}()
	ctx, cancel := context.WithTimeout(c.base, c.run)
	defer cancel()
	return c.continueRun(ctx, tenantID, a)
}

// enter says that this process runs the evaluation, and is false when it already does: one evaluation runs once at a time here, whatever the clock says. It is kept by version, because the next wait of
// the same investigation can end before the goroutine of the last evaluation has.
func (c *waitContinuation) enter(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.here[key] {
		return false
	}
	if c.here == nil {
		c.here = map[string]bool{}
	}
	c.here[key] = true
	return true
}

func (c *waitContinuation) leave(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.here, key)
}

func (c *waitContinuation) runs(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.here[key]
}

func evaluationKey(a investigations.About) string {
	return a.Investigation.ID + "@" + strconv.FormatInt(a.Investigation.Version, 10)
}

// continueRun runs the evaluation as the session the investigation recorded, on the latest admitted version of its intent.
func (c *waitContinuation) continueRun(ctx context.Context, tenantID string, a investigations.About) error {
	w, err := tenantWaiting{rec: c.stores}.WaitingOf(ctx, tenantID, a.CorrelationID)
	if err != nil {
		return err
	}
	if w.Investigation.ID != a.Investigation.ID || w.Investigation.Version != a.Investigation.Version {
		return orchestrator.ErrStaleVersion // it ended while this one waited for its place: Trust is not asked again
	}
	s, err := recordedSession(tenantID, w)
	if err != nil {
		return err
	}
	adm, err := c.admit.Lookup(ctx, s, w.InputReceivedRef)
	if err != nil {
		return err
	}
	t := orchestrator.Turn{InvestigationID: a.Investigation.ID, CorrelationID: a.CorrelationID, Text: waitText, InputReceivedRef: w.InputReceivedRef, RequestID: adm.RequestID}
	_, err = c.runner.ContinueAfterAnswer(orchestrator.WithTurnID(ctx, evaluationID(tenantID, a.Investigation)), s, t, a.Investigation, a.IntentRef)
	return err
}

// recordedSession is the session an investigation recorded at its start, and never another (INV-12).
func recordedSession(tenantID string, w investigations.Waiting) (orchestrator.Session, error) {
	return recovery.NewRecoverySession(recovery.Candidate{TenantID: tenantID, PrincipalRef: w.Session.PrincipalID}, investigations.RecordedSession{PrincipalID: w.Session.PrincipalID, PrincipalRole: w.Session.Role, AuthnRef: w.Session.AuthnRef, AssertedBy: w.Session.AssertedBy})
}

// evaluationID keys what Trust records in this evaluation, in the form of a request ID: the same for a second run of the same evaluation, and never the one of an earlier evaluation or a message.
func evaluationID(tenantID string, inv orchestrator.Investigation) string {
	return keyOf("wait", tenantID, inv)
}

func keyOf(what, tenantID string, inv orchestrator.Investigation) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%s\x00%d", what, tenantID, inv.ID, inv.Version))
	h := hex.EncodeToString(sum[:16])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// spent says whether the conversation spent a grant or sent a write: its outcome may be unknown, so nothing is evaluated that could send another (INV-07, AGENT-08).
func (c *waitContinuation) spent(ctx context.Context, tenantID, correlationID string) (bool, error) {
	rows, err := c.rows.Chain(ctx, tenantID)
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.CorrelationID == correlationID && (r.EventType == "GRANT_SPENT" || r.EventType == "DISPATCH_ATTEMPTED") {
			return true, nil
		}
	}
	return false, nil
}

// resume runs again every evaluation that a stopped process owes. It waits for a place, so a start with many of them runs them in turn.
func (c *waitContinuation) resume(ctx context.Context) { c.runOwed(ctx, claimOwed) }

// pass is the round a running process makes: an evaluation that met a fault is run again once the Record has been still for a run's time, and a wait whose time has come has its timer started again, in case
// the timer gave up while every place was taken. Both are judged from Postgres (INV-30); a timer that still runs is found and not doubled.
func (c *waitContinuation) pass(ctx context.Context) {
	c.runOwed(ctx, claimStill)
	if c.rearm == nil {
		return
	}
	for _, tenant := range c.tenants() {
		waiting, err := c.list(ctx, tenant, (*investigations.Store).WaitingForATime)
		if err != nil {
			c.failed("", err)
			continue
		}
		for _, a := range waiting {
			if ctx.Err() != nil {
				return
			}
			if a.WaitUntil.IsZero() || a.WaitUntil.After(c.clock.Now()) {
				continue
			}
			c.rearm(ctx, tenant, a.Investigation.ID, a.Investigation.Version)
		}
	}
}

// runOwed runs, in turn, the evaluations that began and did not end, and that may be run again.
func (c *waitContinuation) runOwed(ctx context.Context, kind claimKind) {
	for _, tenant := range c.tenants() {
		owed, err := c.list(ctx, tenant, (*investigations.Store).Owed)
		if err != nil {
			c.failed("", err)
			continue
		}
		for _, a := range owed {
			if !c.resumeOne(ctx, tenant, a, kind) {
				return
			}
		}
		c.startOwed(ctx, tenant)
	}
}

func (c *waitContinuation) list(ctx context.Context, tenant string, read func(*investigations.Store, context.Context, string) ([]investigations.About, error)) ([]investigations.About, error) {
	store, err := c.stores.For(tenant)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.run)
	defer cancel()
	return read(store, ctx, tenant)
}

func (c *waitContinuation) resumeOne(ctx context.Context, tenant string, a investigations.About, kind claimKind) bool {
	if c.runs(evaluationKey(a)) {
		return true // it needs no second place
	}
	select {
	case c.slots <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	c.mu.Lock()
	if c.shut {
		c.mu.Unlock()
		<-c.slots
		return false
	}
	c.wg.Add(1)
	c.mu.Unlock()
	release := func() { <-c.slots; c.wg.Done() }
	run, err := c.claim(ctx, tenant, a, kind)
	if err != nil {
		c.failed(a.Investigation.ID, err)
	}
	if !run {
		release()
		return true
	}
	go c.evaluate(tenant, a, release)
	return true
}

func (c *waitContinuation) tenants() []string {
	out := make([]string, 0, len(c.stores.stores))
	for tenant := range c.stores.stores {
		out = append(out, tenant)
	}
	slices.Sort(out)
	return out
}

// Shutdown refuses new evaluations and waits for those running, each bounded by the run timeout.
func (c *waitContinuation) Shutdown() {
	c.mu.Lock()
	c.shut = true
	c.mu.Unlock()
	c.wg.Wait()
}

// waitGap is what /readyz says when a waiting investigation is not evaluated again when its time comes.
const waitGap = "waits: a waiting investigation is not evaluated again"

// buildWaitContinuation builds the continuation over the parts of the messages route, and gives the timer the times of the waits. With no route or no worker settings there is nothing to build it for.
func buildWaitContinuation(ctx context.Context, env Env, clk clock.Clock, c Components, rec *orchestratorRecorder, runner *orchestrator.WriteRunner, failed func(string, error)) (*waitContinuation, []string, error) {
	if c.Messages == nil || c.Messages.lapses == nil {
		return nil, nil, nil
	}
	cfg, configured, err := parseStartConfig(env)
	if err != nil || !configured {
		return nil, nil, err
	}
	decider := failureDeciderOf(c.Ports.Trust)
	if rec == nil || runner == nil || c.Records == nil || c.Ports.Admissions == nil || decider == nil {
		return nil, []string{waitGap}, nil
	}
	table, err := orchestrator.LoadTable()
	if err != nil {
		return nil, nil, err
	}
	w := &waitContinuation{stores: rec, rows: tenantChain{records: c.Records}, admit: c.Ports.Admissions, runner: runner, decider: decider, handoffs: runner, machine: &orchestrator.Machine{Table: table}, clock: clk, repeats: c.Messages.lapses.repeats,
		run: cfg.Run, failed: failed, slots: make(chan struct{}, cfg.Workers), base: context.WithoutCancel(ctx)}
	c.Messages.lapses.waits, w.rearm = w, c.Messages.lapses.Waits
	rec.waitsTime = c.Messages.lapses.Waits
	return w, nil, nil
}
