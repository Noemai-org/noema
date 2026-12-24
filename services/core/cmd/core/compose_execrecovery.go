package main

// STUB (red commit of EXE-02's sweeper caller, A2030): the green replaces this file.

import (
	"context"
	"log/slog"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	// EnvExecutionRecoverIntervalMS is the time between two rounds of the Execution sweeper, in whole milliseconds. Required, no default (AGENT-16).
	EnvExecutionRecoverIntervalMS = "NOEMA_EXECUTION_RECOVER_INTERVAL_MS"
	// EnvExecutionRecoverTimeoutMS is the deadline of one tenant's sweep, in whole milliseconds. Required, no default (AGENT-16).
	EnvExecutionRecoverTimeoutMS = "NOEMA_EXECUTION_RECOVER_TIMEOUT_MS"
)

// executionRecovery is the running sweeper loop.
type executionRecovery struct {
	fatal chan error
}

// Fatal delivers the error that ended the loop on its own.
func (r *executionRecovery) Fatal() <-chan error {
	if r == nil {
		return nil
	}
	return r.fatal
}

func buildExecutionRecovery(ctx context.Context, env Env, clk clock.Clock, side *executionSide, logger *slog.Logger) (*executionRecovery, []string, func(), error) {
	return nil, nil, func() {}, nil
}

func startExecutionRecovery(ctx context.Context, every, timeout, minAge time.Duration, clk clock.Clock, recoverers map[string]controller.Recoverer, logger *slog.Logger) (*executionRecovery, func(), error) {
	return nil, func() {}, nil
}
