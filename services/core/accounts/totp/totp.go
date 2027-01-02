// Package totp is the accounts service's SecondFactor for time-based one-time codes. It does not compute a code: the approved library does, behind Generator (OD-P-363; a
// hand-rolled TOTP is refused, and the library is not in go.mod until the Founder approves it). What this package owns is what the Founder decided on 2 Jan 2027: the period and
// the skew are required values with no default, a code from a step inside the skew is accepted, and each code is single use, spent atomically.
package totp

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"
)

// Generator is the library's code for a secret at a counter (the counter is the Unix time divided by the period).
type Generator interface {
	Code(secret string, counter uint64) (string, error)
}

// Secrets reads an enrolled account's secret. The secret is never logged or returned.
type Secrets interface {
	Secret(ctx context.Context, accountID string) (secret string, enrolled bool, err error)
}

// Used makes a code single use. Spend returns true only for the first call with an account and counter, and it must be atomic (a unique constraint, not a read then a write).
type Used interface {
	Spend(ctx context.Context, accountID string, counter uint64) (first bool, err error)
}

// Config is the Founder's: both fields are required.
type Config struct {
	Period time.Duration
	Skew   *int // steps either side of the current one; a pointer so that an unset value is told from zero
}

// Checker implements accounts.SecondFactor.
type Checker struct {
	cfg  Config
	gen  Generator
	sec  Secrets
	used Used
}

// New refuses an unset or non-positive period and an unset or negative skew. A skew of zero, set on purpose, means the current step only.
func New(cfg Config, g Generator, s Secrets, u Used) (*Checker, error) {
	if cfg.Period <= 0 || cfg.Skew == nil || *cfg.Skew < 0 {
		return nil, errors.New("totp: the period and the skew are Founder values with no default")
	}
	if g == nil || s == nil || u == nil {
		return nil, errors.New("totp: every dependency is required")
	}
	return &Checker{cfg: cfg, gen: g, sec: s, used: u}, nil
}

// match finds the counter, inside the skew, whose code for the secret is the one given. It does not spend it.
func (c *Checker) match(secret, code string, at time.Time) (uint64, bool, error) {
	now := uint64(at.Unix() / int64(c.cfg.Period/time.Second))
	for d := -*c.cfg.Skew; d <= *c.cfg.Skew; d++ {
		counter := now + uint64(int64(d))
		want, err := c.gen.Code(secret, counter)
		if err != nil {
			return 0, false, fmt.Errorf("totp: code: %w", err)
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return counter, true, nil
		}
	}
	return 0, false, nil
}

// Verify is true for a code of a step inside the skew that has not been used. An account with no secret gets false, the same as a wrong code.
func (c *Checker) Verify(ctx context.Context, accountID, code string, at time.Time) (bool, error) {
	secret, enrolled, err := c.sec.Secret(ctx, accountID)
	if err != nil {
		return false, fmt.Errorf("totp: secret: %w", err)
	}
	if !enrolled {
		return false, nil
	}
	counter, ok, err := c.match(secret, code, at)
	if err != nil || !ok {
		return false, err
	}
	first, err := c.used.Spend(ctx, accountID, counter)
	if err != nil {
		return false, fmt.Errorf("totp: spend: %w", err)
	}
	return first, nil
}
