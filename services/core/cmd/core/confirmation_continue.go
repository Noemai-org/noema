package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/recovery"
)

// confirmation_continue.go: what follows a recorded ACCEPT (STM-01: AWAITING_CONFIRMATION to EVALUATING on ACCEPT; REQ-TRU-009; INV-12, INV-17, INV-25; A186; case 8, BEN-AUTH-0953).
// The confirmation route records the answer and nothing else (the Record first). This is the other component the route's comment names: it reads, from the stored request and the stored
// investigation row, which investigation waits and as whom, and has the write runner take it to a fresh evaluation. Nothing here decides: Trust reads the stored answer and the packet
// hash (the ninth bound value) and decides; a grant, if any, is a new one; the run is the requester's recorded session, never the approver's and never a request's (INV-12).

// confirmationIntents reads the correlation and the intent reference a request was made for (trustpg2.Requests.IntentOf, over the tenant's own Trust login).
type confirmationIntents interface {
	IntentOf(ctx context.Context, tenantID, requestID string) (correlationID, intentRef string, found bool, err error)
}

// confirmationWaiting reads the investigation of a correlation (investigations.Store.WaitingOf, over the orchestrator's own login of the tenant).
type confirmationWaiting interface {
	WaitingOf(ctx context.Context, tenantID, correlationID string) (investigations.Waiting, error)
}

// confirmationRunner is the write runner's ContinueAfterConfirmation.
type confirmationRunner interface {
	ContinueAfterConfirmation(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, inv orchestrator.Investigation, intentRef string) (orchestrator.Result, error)
}

// confirmationText is the turn text of a continuation. The runner requires a non-empty text and never reads it again; no stored text exists, and a request's must not be used.
const confirmationText = "confirmation"

// tenantWaiting routes WaitingOf to the orchestrator's own store of the tenant: never another tenant's (INV-12).
type tenantWaiting struct{ rec *orchestratorRecorder }

func (t tenantWaiting) WaitingOf(ctx context.Context, tenantID, correlationID string) (investigations.Waiting, error) {
	if t.rec == nil {
		return investigations.Waiting{}, errors.New("cmd/core: the continuation needs the orchestrator's Recorder")
	}
	st, err := t.rec.For(tenantID)
	if err != nil {
		return investigations.Waiting{}, err
	}
	return st.WaitingOf(ctx, tenantID, correlationID)
}

// confirmationContinuation continues investigations after an ACCEPT. Each continuation runs on its own goroutine, bounded by the run timeout, and Shutdown waits for them.
type confirmationContinuation struct {
	intents confirmationIntents
	waiting confirmationWaiting
	admit   orchestrator.Admissions
	runner  confirmationRunner
	timeout time.Duration
	failed  func(investigationID string, err error)

	base context.Context
	mu   sync.Mutex
	shut bool
	wg   sync.WaitGroup
}

// newConfirmationContinuation refuses a missing port or a timeout that is not positive.
func newConfirmationContinuation(ctx context.Context, intents confirmationIntents, waiting confirmationWaiting, admit orchestrator.Admissions, runner confirmationRunner, timeout time.Duration, failed func(string, error)) (*confirmationContinuation, error) {
	if intents == nil || waiting == nil || admit == nil || runner == nil || failed == nil || timeout <= 0 {
		return nil, errors.New("cmd/core: the confirmation continuation needs its ports, a failure report and a run timeout")
	}
	return &confirmationContinuation{intents: intents, waiting: waiting, admit: admit, runner: runner, timeout: timeout, failed: failed, base: context.WithoutCancel(ctx)}, nil
}

// Continue starts the continuation of the request's investigation and returns at once. It is called after the answer is recorded and only for an ACCEPT; the request's own stored
// correlation and intent say which investigation, never the caller.
func (c *confirmationContinuation) Continue(tenantID, requestID string) {
	c.mu.Lock()
	if c.shut {
		c.mu.Unlock()
		return
	}
	c.wg.Add(1)
	c.mu.Unlock()
	go func() {
		defer c.wg.Done()
		defer func() {
			if recover() != nil {
				c.failed(requestID, errors.New("cmd/core: the confirmation continuation panicked")) // the value is not kept: it can hold request data
			}
		}()
		ctx, cancel := context.WithTimeout(c.base, c.timeout)
		defer cancel()
		if id, err := c.run(ctx, tenantID, requestID); err != nil {
			c.failed(id, err)
		}
	}()
}

// run is one continuation. It returns the investigation ID it named (the request's ID when none was reached) and an error for anything but a continuation that is not needed.
func (c *confirmationContinuation) run(ctx context.Context, tenantID, requestID string) (string, error) {
	corr, intentRef, found, err := c.intents.IntentOf(ctx, tenantID, requestID)
	if err != nil {
		return requestID, err
	}
	if !found {
		return requestID, errors.New("cmd/core: the answered request is not in the store")
	}
	w, err := c.waiting.WaitingOf(ctx, tenantID, corr)
	if err != nil {
		return requestID, err
	}
	s, err := recovery.NewRecoverySession(recovery.Candidate{TenantID: tenantID, PrincipalRef: w.Session.PrincipalID}, investigations.RecordedSession{PrincipalID: w.Session.PrincipalID, PrincipalRole: w.Session.Role, AuthnRef: w.Session.AuthnRef, AssertedBy: w.Session.AssertedBy})
	if err != nil {
		return w.Investigation.ID, err
	}
	adm, err := c.admit.Lookup(ctx, s, w.InputReceivedRef)
	if err != nil {
		return w.Investigation.ID, err
	}
	t := orchestrator.Turn{InvestigationID: w.Investigation.ID, CorrelationID: corr, Text: confirmationText, InputReceivedRef: w.InputReceivedRef, RequestID: adm.RequestID}
	_, err = c.runner.ContinueAfterConfirmation(ctx, s, t, w.Investigation, intentRef)
	if errors.Is(err, orchestrator.ErrNotResumable) || errors.Is(err, orchestrator.ErrStaleVersion) {
		return w.Investigation.ID, nil // another reply or run took it first: a continuation is made once
	}
	return w.Investigation.ID, err
}

// Shutdown refuses new continuations and waits for those running, each bounded by its timeout.
func (c *confirmationContinuation) Shutdown() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.shut = true
	c.mu.Unlock()
	c.wg.Wait()
}

// buildConfirmationContinuation connects the route to the write runner. It changes nothing when there is no route (or one with no store, which answers 503 already), no write runner or none of the investigation workers' settings
// (the run timeout is theirs, AGENT-16: no number of this file's own); the route then still records the answer. A route whose store cannot read an intent is a named gap.
func buildConfirmationContinuation(ctx context.Context, env Env, c Components, rec *orchestratorRecorder, runner *orchestrator.WriteRunner, failed func(string, error)) (Components, *confirmationContinuation, []string, error) {
	if c.Confirmations == nil || c.Confirmations.Requests == nil || runner == nil || rec == nil || c.Ports.Admissions == nil {
		return c, nil, nil, nil
	}
	cfg, configured, err := parseStartConfig(env)
	if err != nil {
		return c, nil, nil, err
	}
	if !configured {
		return c, nil, nil, nil
	}
	intents, ok := c.Confirmations.Requests.(confirmationIntents)
	if !ok {
		return c, nil, []string{"confirmations: the store cannot read an intent"}, nil
	}
	cont, err := newConfirmationContinuation(ctx, intents, tenantWaiting{rec: rec}, c.Ports.Admissions, runner, cfg.Run, failed)
	if err != nil {
		return c, nil, nil, err
	}
	routed := *c.Confirmations
	routed.Continue = cont.Continue
	c.Confirmations = &routed
	return c, cont, nil, nil
}
