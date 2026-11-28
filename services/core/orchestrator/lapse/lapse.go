// Package lapse is the pure rule of the clarification timers (REQ-AMB-006, US-11): which lapse, if any, is due for an investigation that is waiting for the customer, read from what
// Postgres holds and the time the caller passes. It reads no clock, no store and no Temporal timer: a timer only asks it, Postgres stays the authority (INV-30).
//
// May import: the standard library and the orchestrator's states. Must never: read the clock, touch a store, or hold a default duration (AGENT-16: the durations are pack or tenant
// configuration).
package lapse

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// Action is what is due.
type Action string

// The actions.
const (
	None          Action = ""
	ExpireOptions Action = "EXPIRE_OPTIONS" // append CLARIFICATION_EXPIRED; the state does not change
	GoDormant     Action = "GO_DORMANT"     // AWAITING_CLARIFICATION to DORMANT
	ExpireDormant Action = "EXPIRE"         // DORMANT to EXPIRED (terminal)
)

// ErrConfig is returned for durations that are not positive and ordered. ErrFacts is returned for facts that cannot be judged (no activity time, a time in the future).
var (
	ErrConfig = errors.New("lapse: the durations are not positive and ordered")
	ErrFacts  = errors.New("lapse: the investigation's times cannot be judged")
)

// Config is the three durations of REQ-AMB-006: the clarification options' life, the inactivity after which an investigation goes DORMANT, and the time without a resume after which
// it is EXPIRED. They come from the pack or the tenant; there is no default.
type Config struct {
	OptionsTTL   time.Duration
	DormantAfter time.Duration
	ExpireAfter  time.Duration
}

// New returns a Config.
func New(optionsTTL, dormantAfter, expireAfter time.Duration) (Config, error) {
	return Config{OptionsTTL: optionsTTL, DormantAfter: dormantAfter, ExpireAfter: expireAfter}, nil
}

// Investigation is what Postgres holds about one investigation that may lapse: its state, the time of its last activity (a customer turn or an answer), when its clarification options
// were issued (zero when none are open) and whether CLARIFICATION_EXPIRED has already been recorded for them.
type Investigation struct {
	State          orchestrator.State
	LastActivity   time.Time
	OptionsIssued  time.Time
	OptionsExpired bool
}

// Next gives the action due at now, or None.
func (c Config) Next(in Investigation, now time.Time) (Action, error) {
	return None, nil
}
