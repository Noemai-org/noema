package main

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// obs_append_bound.go: the bound of the Record append observer (OBS-06; REQ-OBS-002, REQ-AUD-001; INV-21, AGENT-16, AGENT-21; EL's P2 on noema#1630).
//
// The hook that times a Record append runs inside Append, under the chain head lock, so a hook that blocked would lengthen the head lock for every writer of the tenant. It is therefore run with a
// bound (chain.Observer), and the bound is NOEMA_METRICS_APPEND_OBSERVE_BOUND_MS: no default in code, a pack or a Compose file (AGENT-16). Its value is the Founder's (status/OBS-06.md).
//
//   - Absent: the append timing does not start. No appender is given an observer, noema_record_append_ms stays empty, and one fixed line is logged. The core still starts: a diagnostic is not a reason
//     to stop the Record. (To make the core refuse to start without it, return an error for the absent case in configureAppendObserver: one line and one test.)
//   - Present and not a positive whole number of milliseconds that fits a duration: an error that names the setting and never the value; the process does not start.
//   - Present and valid: one chain.Observer, shared by every observed appender, so that one stuck hook costs one goroutine.
const EnvMetricsAppendObserveBound = "NOEMA_METRICS_APPEND_OBSERVE_BOUND_MS"

// appendObserveBound reads the setting: absent is (0, false, nil); present and invalid is an error.
func appendObserveBound(env Env) (time.Duration, bool, error) {
	if env.Getenv == nil || env.Getenv(EnvMetricsAppendObserveBound) == "" {
		return 0, false, nil
	}
	d, err := readMillis(env, EnvMetricsAppendObserveBound)
	if err != nil {
		return 0, false, err
	}
	return d, true, nil
}

// configureAppendObserver gives the metrics their bounded append observer from the setting. It must run before any component is built, because each Record appender takes the observer when it is made.
func configureAppendObserver(env Env, o *obsMetrics, logger *slog.Logger) error {
	bound, on, err := appendObserveBound(env)
	switch {
	case err != nil:
		return fmt.Errorf("cmd/core: %w", err)
	case o == nil:
		return nil
	case !on:
		if logger != nil {
			logger.Warn("record append timing not started: " + EnvMetricsAppendObserveBound + " is not set (it has no default)")
		}
		return nil
	}
	hook, err := chain.NewObserver(o.clk, bound, o.recordAppend)
	if err != nil {
		return fmt.Errorf("cmd/core: %w", err)
	}
	o.appendObs = hook
	return nil
}
