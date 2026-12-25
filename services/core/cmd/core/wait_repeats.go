package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
)

// repeatLimits reads the number each pack declares.
func repeatLimits(clarificationsIn) func(tenantID, intentNode string) int {
	return func(string, string) int { return 0 }
}

// claimKind says what is known of the evaluation that would be repeated.
type claimKind int

const (
	claimOwed  claimKind = iota // a start of the process: the one that ran it is taken to have stopped
	claimStill                  // a round: nothing is done unless the Record has been still for a run's time
	claimEnded                  // this process's own evaluation has just failed: there is nothing to repeat now
)

func (c *waitContinuation) claim(context.Context, string, investigations.About, claimKind) (bool, error) {
	return false, nil
}
