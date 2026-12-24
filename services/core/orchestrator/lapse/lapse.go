// Package lapse is the pure rule of the clarification timers (REQ-AMB-006, US-11): which lapse, if any, is due for an investigation that is waiting for the customer, read from what
// Postgres holds and the time the caller passes. It reads no clock, no store and no Temporal timer: a timer only asks it, Postgres stays the authority (INV-30).
//
// May import: the standard library and the orchestrator's states. Must never: read the clock, touch a store, or hold a default duration (AGENT-16: the durations are pack or tenant
// configuration).
package lapse

import (
	"context"
	"errors"
	"fmt"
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
	if optionsTTL <= 0 || dormantAfter <= 0 || expireAfter <= 0 || optionsTTL > dormantAfter || dormantAfter >= expireAfter {
		return Config{}, ErrConfig
	}
	return Config{OptionsTTL: optionsTTL, DormantAfter: dormantAfter, ExpireAfter: expireAfter}, nil
}

// Rules gives the Config of an investigation of a tenant whose latest admitted intent has the node (A1972): the times of the pack that declares it. An empty node is an investigation the Record holds
// no intent for. Times it cannot give are an error, never a default.
type Rules func(ctx context.Context, tenantID, intentNode string) (Config, error)

// Always is the Rules of one Config for every intent.
func Always(c Config) Rules {
	return func(context.Context, string, string) (Config, error) { return c, nil }
}

// Investigation is what Postgres holds about one investigation that may lapse: its state, the time of its last activity (a customer turn or an answer), when its clarification options
// were issued (zero when none are open) and whether CLARIFICATION_EXPIRED has already been recorded for them.
type Investigation struct {
	State          orchestrator.State
	LastActivity   time.Time
	OptionsIssued  time.Time
	OptionsExpired bool
	IntentNode     string // the node of its latest admitted intent, "" when there is none: it selects the pack whose times apply (A1972)
}

// Next gives the action due at now, or None.
//
// AWAITING_CLARIFICATION: the options expire at OptionsTTL after they were issued (once: CLARIFICATION_EXPIRED is not recorded twice, and it is recorded before the state changes), and the
// investigation goes DORMANT at DormantAfter after its last activity. DORMANT: it is EXPIRED at ExpireAfter after its last activity (safer reading, AGENT-20: the earlier of the two
// readings of "72 hours without a resume"; the plan's text does not say whether the 72 hours start at the last activity or at dormancy). Any other state never lapses. A lapse is due AT
// its time, never before. Facts that cannot be judged (no last activity, a time after now) are an error, never a lapse and never "nothing is due"; no options issued (a zero time) is not one: there is nothing to expire and dormancy evaluates from the last activity (A798).
func (c Config) Next(in Investigation, now time.Time) (Action, error) {
	switch in.State {
	case "AWAITING_CLARIFICATION":
		if in.LastActivity.IsZero() || in.LastActivity.After(now) || in.OptionsIssued.After(now) {
			return None, ErrFacts
		}
		// A798: no options issued (a zero time) is not an error: there are no options to expire, and dormancy below still evaluates from the last activity.
		if !in.OptionsIssued.IsZero() && !in.OptionsExpired && now.Sub(in.OptionsIssued) >= c.OptionsTTL {
			return ExpireOptions, nil
		}
		if now.Sub(in.LastActivity) >= c.DormantAfter {
			return GoDormant, nil
		}
	case "DORMANT":
		if in.LastActivity.IsZero() || in.LastActivity.After(now) {
			return None, ErrFacts
		}
		if now.Sub(in.LastActivity) >= c.ExpireAfter {
			return ExpireDormant, nil
		}
	}
	return None, nil
}

// Limits is the pack's three clarification times, each in milliseconds (platform/trustlimits.Limits has these accessors). The package declares what it reads and imports no pack code.
type Limits interface {
	ClarificationOptionsExpiryMS() (int, error)
	ClarificationDormancyMS() (int, error)
	ClarificationExpiryMS() (int, error)
}

// FromLimits builds the Config from the pack's three times (A803 item 1, A808; AGENT-16: no number here). An accessor that cannot answer is an error and no Config.
func FromLimits(l Limits) (Config, error) {
	options, err := l.ClarificationOptionsExpiryMS()
	if err != nil {
		return Config{}, fmt.Errorf("lapse: the options expiry: %w", err)
	}
	dormancy, err := l.ClarificationDormancyMS()
	if err != nil {
		return Config{}, fmt.Errorf("lapse: the dormancy: %w", err)
	}
	expiry, err := l.ClarificationExpiryMS()
	if err != nil {
		return Config{}, fmt.Errorf("lapse: the expiry: %w", err)
	}
	return New(time.Duration(options)*time.Millisecond, time.Duration(dormancy)*time.Millisecond, time.Duration(expiry)*time.Millisecond)
}
