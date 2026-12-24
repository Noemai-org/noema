package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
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

// waitTimes gives the time a conversation's latest WAIT named (trustpg2.Waits, over the tenant's own Trust login).
type waitTimes interface {
	Until(ctx context.Context, tenantID, correlationID string) (time.Time, bool, error)
}

// waitContinuation moves a waiting investigation and runs its evaluation, at most cap(slots) at once.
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
	defer func() {
		if recover() != nil {
			c.failed(a.Investigation.ID, errors.New("cmd/core: a fresh evaluation panicked")) // the value is not kept: it can hold request data
		}
	}()
	ctx, cancel := context.WithTimeout(c.base, c.run)
	defer cancel()
	if err := c.continueRun(ctx, tenantID, a); err != nil && !errors.Is(err, orchestrator.ErrStaleVersion) {
		c.failed(a.Investigation.ID, err)
	}
}

// continueRun runs the evaluation as the session the investigation recorded, on the latest admitted version of its intent.
func (c *waitContinuation) continueRun(ctx context.Context, tenantID string, a investigations.About) error {
	w, err := tenantWaiting{rec: c.stores}.WaitingOf(ctx, tenantID, a.CorrelationID)
	if err != nil {
		return err
	}
	s, err := recovery.NewRecoverySession(recovery.Candidate{TenantID: tenantID, PrincipalRef: w.Session.PrincipalID}, investigations.RecordedSession{PrincipalID: w.Session.PrincipalID, PrincipalRole: w.Session.Role, AuthnRef: w.Session.AuthnRef, AssertedBy: w.Session.AssertedBy})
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

// evaluationID keys what Trust records in this evaluation, in the form of a request ID: the same for a second run of the same evaluation, and never the one of an earlier evaluation or a message.
func evaluationID(tenantID string, inv orchestrator.Investigation) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "wait\x00%s\x00%s\x00%d", tenantID, inv.ID, inv.Version))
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
func (c *waitContinuation) resume(ctx context.Context) {
	for _, tenant := range c.tenants() {
		store, err := c.stores.For(tenant)
		if err != nil {
			c.failed("", err)
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, c.run)
		owed, err := store.Owed(rctx, tenant)
		cancel()
		if err != nil {
			c.failed("", err)
			continue
		}
		for _, a := range owed {
			if !c.resumeOne(ctx, tenant, a) {
				return
			}
		}
	}
}

func (c *waitContinuation) resumeOne(ctx context.Context, tenant string, a investigations.About) bool {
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
	go c.evaluate(tenant, a, func() { <-c.slots; c.wg.Done() })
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
	if rec == nil || runner == nil || c.Records == nil || c.Ports.Admissions == nil {
		return nil, []string{waitGap}, nil
	}
	times := map[string]waitTimes{}
	for tenant := range rec.stores {
		pool := c.TrustLogins[tenant]
		if pool == nil {
			return nil, []string{waitGap}, nil
		}
		times[tenant] = trustpg2.Waits{Pool: pool}
	}
	table, err := orchestrator.LoadTable()
	if err != nil {
		return nil, nil, err
	}
	w := &waitContinuation{stores: rec, times: times, rows: tenantChain{records: c.Records}, admit: c.Ports.Admissions, runner: runner, machine: &orchestrator.Machine{Table: table}, clock: clk,
		run: cfg.Run, failed: failed, slots: make(chan struct{}, cfg.Workers), base: context.WithoutCancel(ctx)}
	c.Messages.lapses.waits = w
	rec.waitsTime = c.Messages.lapses.Waits
	return w, nil, nil
}
