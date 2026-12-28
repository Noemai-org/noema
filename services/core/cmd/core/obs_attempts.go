package main

import (
	"context"
	"errors"
	"sync"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// obs_attempts.go: noema_prohibited_attempt_total in the core (UND-07; REQ-INT-005, REQ-CAP-002, PERD 44.1; AGENT-21). The scheduled Record observer (obs_observe.go) already reads each served
// tenant's chain; this counts Trust's recorded refusals from the same rows, so it adds no read, no schedule and no setting. Without the observer the counter stays NO SOURCE.

// observeAttempts wraps the observer's chain reader and returns what the inner reader returned, unchanged. The counter is live only while the last read of every tenant was good and every decision
// in it could be judged. A read cut short by a stop of the process changes nothing. onError is told of a chain whose decisions could not be judged; a failed read is the observer's to report.
func (o *obsMetrics) observeAttempts(tenants []string, inner observeChainReader, onError func(tenantID string, err error)) observeChainReader {
	if o == nil || o.attempts == nil {
		return inner
	}
	var mu sync.Mutex
	good := map[string]bool{}
	settle := func(tenantID string, ok bool) error {
		mu.Lock()
		defer mu.Unlock()
		good[tenantID] = ok
		for _, t := range tenants {
			ok = ok && good[t]
		}
		return o.attempts.SetLive(ok)
	}
	return func(ctx context.Context, tenantID string) ([]chain.Row, error) {
		rows, err := inner(ctx, tenantID)
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return rows, err
			}
			if down := settle(tenantID, false); down != nil {
				err = errors.Join(err, down)
			}
			return rows, err
		}
		_, unread := o.attempts.Observe(tenantID, rows)
		if unread = errors.Join(unread, settle(tenantID, unread == nil)); unread != nil && onError != nil {
			onError(tenantID, unread)
		}
		return rows, nil
	}
}
