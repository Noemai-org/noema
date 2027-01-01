package controller

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// ErrRecoveryLoopConfig is returned by RecoveryLoop.Run, at once and before any call, when a required part is missing.
var ErrRecoveryLoopConfig = errors.New(errPrefix + "the recovery loop is not fully configured")

// Recoverer is the one method of the Controller that the loop calls.
type Recoverer interface {
	RecoverAged(ctx context.Context, tenantID string, minAge time.Duration) (int, error)
}

// RecoveryLoop is the caller of the Execution sweeper (A2030; PERD 27.1, EC-E09, REQ-EXE-006). Every Every, for each tenant in the given order, it calls that tenant's own Recoverer under a
// deadline of Timeout, for the attempts spent at least MinAge ago. It dispatches nothing: the only thing the sweeper writes is a receipt with OUTCOME_UNKNOWN, which Outcome then verifies.
// The interval, the deadline and the minimum age are required: the loop has no default for any of them (AGENT-16), and an incomplete loop returns ErrRecoveryLoopConfig at once.
// The clock is the clock interface; a jump of many intervals runs one round.
type RecoveryLoop struct {
	Clock   clock.Clock
	Every   time.Duration
	Timeout time.Duration
	MinAge  time.Duration
	// Tenants are swept in this order each round; each has its own Recoverer, on that tenant's own login (INV-12).
	Tenants    []string
	Recoverers map[string]Recoverer
	// OnError receives the tenant and the error of a sweep that failed; the other tenants are still swept and the next round still runs.
	OnError func(tenantID string, err error)
	// OnWritten receives the tenant and the number of receipts a sweep wrote, when it wrote any: each is an attempt a process died holding.
	OnWritten func(tenantID string, written int)
	// OnSettleError receives the tenant and the *SettleError of a pass whose receipts were written but whose summary events were not (SEC-24). Optional: when nil it goes to OnError, as any other failure.
	OnSettleError func(tenantID string, err error)
}

// Validate says whether the loop is complete; Run refuses an incomplete one with the same error, and a composition can ask before it starts anything.
func (l *RecoveryLoop) Validate() error {
	if l.Clock == nil || l.Every <= 0 || l.Timeout <= 0 || l.MinAge <= 0 || len(l.Tenants) == 0 || l.OnError == nil || l.OnWritten == nil {
		return fmt.Errorf("%w: it needs a clock, a positive interval, deadline and minimum age, tenants and both reporters", ErrRecoveryLoopConfig)
	}
	for _, t := range l.Tenants {
		if r, ok := l.Recoverers[t]; !ok || r == nil {
			return fmt.Errorf("%w: a tenant has no sweeper", ErrRecoveryLoopConfig)
		}
	}
	return nil
}

// Run is the loop. It returns ErrRecoveryLoopConfig at once when the configuration is not complete, and nil when ctx is cancelled; it never returns for any other reason.
func (l *RecoveryLoop) Run(ctx context.Context) error {
	if err := l.Validate(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-l.Clock.After(l.Every):
		}
		for _, tenant := range l.Tenants {
			if ctx.Err() != nil {
				return nil
			}
			l.one(ctx, tenant)
		}
	}
}

// one sweeps one tenant under its own deadline, and cancels the deadline whatever happens.
func (l *RecoveryLoop) one(ctx context.Context, tenant string) {
	sctx, cancel := context.WithTimeout(ctx, l.Timeout)
	defer cancel()
	n, err := l.Recoverers[tenant].RecoverAged(sctx, tenant, l.MinAge)
	if n > 0 {
		l.OnWritten(tenant, n)
	}
	var se *SettleError
	switch {
	case err == nil:
	case errors.As(err, &se) && l.OnSettleError != nil:
		l.OnSettleError(tenant, err)
	default:
		l.OnError(tenant, err)
	}
}
