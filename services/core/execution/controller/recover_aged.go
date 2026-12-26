package controller

import (
	"context"
	"fmt"
	"time"
)

// RecoverAged is Recover for the attempts spent at least minAge ago (A2030). The sweeper has to run while the process lives, and a spent attempt with no receipt may be one that a live
// Execute is still dispatching; a receipt written for it now would say OUTCOME_UNKNOWN about a write that is about to be receipted. minAge is required and positive, and it is the caller's
// to set: it is never less than the longest an Execute may run (the bound of the Execute's own context), after which no live Execute can still hold the attempt. An attempt spent in the
// future of this clock (the clocks disagree) counts as young. A receipt written here is still never a dispatch (EC-E09): the attempt is left to Outcome's read of the target.
func (c *Controller) RecoverAged(ctx context.Context, tenantID string, minAge time.Duration) (int, error) {
	if minAge <= 0 {
		return 0, fmt.Errorf("%sthe sweeper needs a positive minimum age", errPrefix)
	}
	cutoff := c.Clock.Now().Add(-minAge)
	return c.recoverWhere(ctx, tenantID, func(p Pending) bool { return !p.SpentAt.After(cutoff) })
}
