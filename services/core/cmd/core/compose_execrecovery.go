package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// The Execution sweeper's caller (A2030; REQ-EXE-006, REQ-OPS-003; EC-E09, INV-07, AGENT-16). `Controller.Recover` writes the OUTCOME_UNKNOWN receipt of a spent attempt that has none (the
// process died between the spend and the receipt); until now nothing called it. Its two settings are required and have no default. The minimum age of an attempt is not a third setting:
// it is the side's own required Execute timeout, after which no live Execute can still hold the attempt.
const (
	// EnvExecutionRecoverIntervalMS is the time between two rounds of the Execution sweeper, in whole milliseconds. Required, no default (AGENT-16).
	EnvExecutionRecoverIntervalMS = "NOEMA_EXECUTION_RECOVER_INTERVAL_MS"
	// EnvExecutionRecoverTimeoutMS is the deadline of one tenant's sweep, in whole milliseconds. Required, no default (AGENT-16).
	EnvExecutionRecoverTimeoutMS = "NOEMA_EXECUTION_RECOVER_TIMEOUT_MS"
)

// executionRecovery is the running sweeper loop.
type executionRecovery struct {
	fatal chan error
	done  chan struct{}
}

// Done is closed once the loop has stopped.
func (r *executionRecovery) Done() <-chan struct{} { return r.done }

// Fatal delivers the error that ended the loop on its own (it ends on its own only on a configuration it refuses, which the build checked first).
func (r *executionRecovery) Fatal() <-chan error {
	if r == nil {
		return nil
	}
	return r.fatal
}

// buildExecutionRecovery builds the loop over the Controllers of the Execution side and starts it under ctx. With no side, or a side with no Controllers (not configured, or with gaps of
// its own), it builds nothing and names no gap: the side's own gaps say why. With the side built and a setting missing it names the missing setting, in a fixed order and with no value,
// and starts nothing. A setting that is present and not a positive whole number of milliseconds is an error that names it and never its value (AGENT-13). The returned function stops the
// loop and is safe to call more than once.
func buildExecutionRecovery(ctx context.Context, env Env, clk clock.Clock, side *executionSide, logger *slog.Logger) (*executionRecovery, []string, func(), error) {
	noop := func() {}
	plan, gaps, err := executionRecoveryPlan(env, side)
	if err != nil || len(gaps) > 0 || plan == nil {
		return nil, gaps, noop, err
	}
	recoverers := make(map[string]controller.Recoverer, len(side.Controllers))
	for tenant, ctl := range side.Controllers {
		recoverers[tenant] = ctl
	}
	rec, stop, err := startExecutionRecovery(ctx, plan.every, plan.timeout, plan.minAge, clk, recoverers, logger)
	if err != nil {
		return nil, nil, noop, err
	}
	return rec, nil, stop, nil
}

// recoveryPlan is what the loop is started with: the two settings and the minimum age (the larger of the side's Execute timeout and the worker's activity timeout).
type recoveryPlan struct{ every, timeout, minAge time.Duration }

// executionRecoveryPlan reads the settings. No plan and no gap when there is no side to sweep; the gaps (fixed text, no value) when one is missing; an error that names the setting when one
// is present and invalid, whether or not there is a side.
func executionRecoveryPlan(env Env, side *executionSide) (*recoveryPlan, []string, error) {
	every, haveEvery, err := millis(env, EnvExecutionRecoverIntervalMS)
	if err != nil {
		return nil, nil, err
	}
	timeout, haveTimeout, err := millis(env, EnvExecutionRecoverTimeoutMS)
	if err != nil {
		return nil, nil, err
	}
	activity, _, err := millis(env, EnvTemporalActivityTimeout)
	if err != nil {
		return nil, nil, err
	}
	if side == nil || len(side.Controllers) == 0 {
		return nil, nil, nil
	}
	var gaps []string
	if !haveEvery {
		gaps = append(gaps, "execution recovery: "+EnvExecutionRecoverIntervalMS+" missing")
	}
	if !haveTimeout {
		gaps = append(gaps, "execution recovery: "+EnvExecutionRecoverTimeoutMS+" missing")
	}
	if side.ExecuteTimeout <= 0 {
		gaps = append(gaps, "execution recovery: the Execute timeout is not set")
	}
	if len(gaps) > 0 {
		return nil, gaps, nil
	}
	// A workflow activity holds a write for up to the activity timeout, which is a separate setting and may exceed the Execute timeout; the sweeper must not write OUTCOME_UNKNOWN over an
	// attempt a live activity still holds (INV-07, EC-E09). With no worker configured the activity timeout is unset (zero) and the Execute timeout alone bounds a live attempt.
	return &recoveryPlan{every: every, timeout: timeout, minAge: max(side.ExecuteTimeout, activity)}, nil, nil
}

// startExecutionRecovery starts the loop over the given sweepers, one for each tenant, in sorted tenant order. An incomplete loop is refused before anything starts. A sweep that wrote
// receipts is logged with the tenant and the count; one that failed with the tenant and the class of the error, never its text (AGENT-13).
func startExecutionRecovery(ctx context.Context, every, timeout, minAge time.Duration, clk clock.Clock, recoverers map[string]controller.Recoverer, logger *slog.Logger) (*executionRecovery, func(), error) {
	if logger == nil {
		return nil, func() {}, errors.New("cmd/core: the execution recovery loop needs a logger")
	}
	tenants := make([]string, 0, len(recoverers))
	for t := range recoverers {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	loop := &controller.RecoveryLoop{
		Clock: clk, Every: every, Timeout: timeout, MinAge: minAge, Tenants: tenants, Recoverers: recoverers,
		OnError: func(tenantID string, err error) {
			logger.Error("execution recovery sweep", "tenant_id", tenantID, "error_class", fmt.Sprintf("%T", err)) // the error text is never logged (AGENT-13)
		},
		OnWritten: func(tenantID string, written int) {
			logger.Warn("execution recovery wrote OUTCOME_UNKNOWN receipts for spent attempts that had none", "tenant_id", tenantID, "written", written)
		},
	}
	if err := loop.Validate(); err != nil {
		return nil, func() {}, fmt.Errorf("cmd/core: the execution recovery loop: %w", err)
	}
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	rec := &executionRecovery{fatal: make(chan error, 1), done: done}
	go func() {
		defer close(done)
		if err := loop.Run(rctx); err != nil {
			rec.fatal <- err
		}
	}()
	var once sync.Once
	return rec, func() { once.Do(func() { cancel(); <-done }) }, nil
}
