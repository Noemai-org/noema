package main

import (
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
)

// The Outcome watch's settings (STM-01, A1191; REQ-VER-004, REQ-VER-007, REQ-SEC-004; INV-29, AGENT-16). All four are required and none has a default; a missing one is a named gap of /readyz.
const (
	// NOEMA_OUTCOME_DSN_DIR (EnvOutcomeDSNDir, execution.go) is the directory of Outcome's own per-tenant logins (outcome_rw); the watch reads the same one.
	// EnvOutcomeKeyDir is the directory of the core-outcome Record signing keys.
	EnvOutcomeKeyDir = "NOEMA_OUTCOME_KEY_DIR"
	// EnvOutcomeKeyMaxActive is the overlap bound of that key ring, 1 to 999 (A739).
	EnvOutcomeKeyMaxActive = "NOEMA_OUTCOME_KEY_MAX_ACTIVE"
	// EnvOutcomeWatchSweepMS is the time between two rounds of the watch sweep, in whole milliseconds. The sweep is the REQ-VER-004 fallback of the Temporal timer, which is the primary closer.
	EnvOutcomeWatchSweepMS = "NOEMA_OUTCOME_WATCH_SWEEP_MS"
)

// outcomeWatchSettings are the four settings, once all are given and valid.
type outcomeWatchSettings struct {
	DSNDir, KeyDir string
	KeyMaxActive   int
	SweepEvery     time.Duration
}

// outcomeWatch is the built component: the sweep loop. It is nil until the loop can be built whole (see outcomeWatchSettingsFrom's caller): /readyz names "outcome watch" while it is.
type outcomeWatch struct {
	Sweeper *postremedy.Sweeper
}

// outcomeWatchSettingsFrom reads the four settings. An absent one is named in missing, in the order of the constants; a present one that is not valid is an error that names the setting and never
// echoes the value (AGENT-13). With any missing, the settings are the zero value: nothing is invented.
func outcomeWatchSettingsFrom(env Env) (set outcomeWatchSettings, missing []string, err error) {
	get := func(name string) string {
		if env.Getenv == nil {
			return ""
		}
		return env.Getenv(name)
	}
	names := []string{EnvOutcomeDSNDir, EnvOutcomeKeyDir, EnvOutcomeKeyMaxActive, EnvOutcomeWatchSweepMS}
	for _, n := range names {
		if get(n) == "" {
			missing = append(missing, n)
		}
	}
	var out outcomeWatchSettings
	out.DSNDir, out.KeyDir = get(EnvOutcomeDSNDir), get(EnvOutcomeKeyDir)
	if v := get(EnvOutcomeKeyMaxActive); v != "" {
		n, err := parseKeyOverlap(EnvOutcomeKeyMaxActive, v) // A739: the one overlap bound of every key ring
		if err != nil {
			return outcomeWatchSettings{}, nil, err
		}
		out.KeyMaxActive = n
	}
	if v := get(EnvOutcomeWatchSweepMS); v != "" {
		d, err := recorderSettingMS(env, EnvOutcomeWatchSweepMS)
		if err != nil {
			return outcomeWatchSettings{}, nil, err
		}
		out.SweepEvery = d
	}
	if len(missing) > 0 {
		return outcomeWatchSettings{}, missing, nil
	}
	return out, nil, nil
}

// checkOutcomeWatch reads the settings and says which are missing, for Components.OutcomeWatchUnbuilt. The sweep loop itself is not built here: its writer needs a rollback timeout and the sweep's
// deadline and page limit, and the ruling (A1191) names no setting for them, so no value is invented (AGENT-16) and "outcome watch" stays a named gap of /readyz until it is decided.
func checkOutcomeWatch(env Env) (missing []string, err error) {
	_, missing, err = outcomeWatchSettingsFrom(env)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the Outcome watch: %w", err)
	}
	return missing, nil
}
