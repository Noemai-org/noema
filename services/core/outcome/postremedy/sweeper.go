package postremedy

import (
	"context"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SweepFunc is one sweep of one tenant: the writer's SweepDue with the limit the composition gives it.
type SweepFunc func(ctx context.Context, tenantID string) (SweepReport, error)

// Sweeper is the sweep loop of STM-01 (A1191; REQ-VER-004, REQ-VER-007; INV-30): one goroutine, stopped by its context, that waits on the injected clock's After and then sweeps each tenant in
// order. The Temporal timer is the primary closer of a watch; this loop is the REQ-VER-004 fallback. It decides nothing and closes nothing itself: a sweep is the writer's SweepDue, and its
// refusals and errors leave the watch open and are handed to OnError, which is required, so no error is swallowed. A failed sweep of one tenant does not stop the others or the loop. Every value is
// the deployment owner's (AGENT-16): there is no default, and a loop with one missing does not start.
type Sweeper struct {
	Clock clock.Clock
	// Every is the time between two rounds. It must be positive.
	Every time.Duration
	// Timeout is the deadline of one tenant's sweep: the writer refuses a context with none. It must be positive.
	Timeout time.Duration
	// Tenants are swept in this order, each round.
	Tenants []string
	Sweep   SweepFunc
	// OnError receives the tenant and the error of a sweep that failed.
	OnError func(tenantID string, err error)
}

// Run is the loop. It returns ErrConfig at once when the configuration is not complete, and nil when ctx is cancelled; it never returns for any other reason.
func (s *Sweeper) Run(ctx context.Context) error {
	if s.Clock == nil || s.Every <= 0 || s.Timeout <= 0 || len(s.Tenants) == 0 || s.Sweep == nil || s.OnError == nil {
		return fmt.Errorf("%w: the sweep loop needs a clock, a positive interval and timeout, tenants, a sweep and an error handler", ErrConfig)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.Clock.After(s.Every):
		}
		for _, tenant := range s.Tenants {
			if ctx.Err() != nil {
				return nil
			}
			s.one(ctx, tenant)
		}
	}
}

// one sweeps one tenant under its own deadline, and cancels the deadline whatever happens.
func (s *Sweeper) one(ctx context.Context, tenant string) {
	sctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	if _, err := s.Sweep(sctx, tenant); err != nil {
		s.OnError(tenant, err)
	}
}
