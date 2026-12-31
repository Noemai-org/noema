// Package hold bounds the held actions of a tenant and of a principal and voids a hold that has outlived its age (TRU-14; A2381 O4; REQ-TRU-010, REQ-STM-001).
//
// It is a pure decision over numbers: the caller counts the holds and passes the limits. The limits are configuration with no default in code (AGENT-16, AGENT-28); the Founder's
// approved values are injected by the deployment and by tests. Holds reserve no budget (O4). Time is passed in, never read here (INV-21).
package hold

import (
	"errors"
	"time"
)

// ReasonCeilingFull is the reason a hold is refused when a ceiling is full. The Founder named it hold_queue_saturated (order of 31 Dec 2026); that word holds the banned workflow term "queue" (neutrality guard, INV-14, and the vocabulary order), so this package keeps a provisional word until the Founder settles the conflict (status/TRU-14.md). Nothing outside this package reads the word yet.
const ReasonCeilingFull = "hold_ceiling_full"

// ErrLimitNotSet is returned for a limit that is zero or negative: a missing value is never replaced by a default.
var ErrLimitNotSet = errors.New("hold: a limit is not set")

// Scope names the ceiling that was full.
type Scope string

const (
	ScopeNone      Scope = ""
	ScopeTenant    Scope = "tenant"
	ScopePrincipal Scope = "principal"
)

// Limits are the ceilings. Build it from configuration.
type Limits struct {
	PerTenant    int
	PerPrincipal int
	MaxAge       time.Duration
}

// Validate refuses any limit that is not positive.
func (l Limits) Validate() error {
	if l.PerTenant <= 0 || l.PerPrincipal <= 0 || l.MaxAge <= 0 {
		return ErrLimitNotSet
	}
	return nil
}

// Counts are the live holds now: of the tenant and of the principal.
type Counts struct {
	Tenant    int
	Principal int
}

// Decision is whether one more hold may be taken.
type Decision struct {
	Admitted bool
	Reason   string
	Scope    Scope
}

// Admit says whether one more hold fits. It fails closed: an unset limit or a negative count admits nothing. When both ceilings are full the tenant is named.
func Admit(l Limits, c Counts) Decision {
	if l.Validate() != nil || c.Tenant < 0 || c.Principal < 0 {
		return Decision{Reason: ReasonCeilingFull, Scope: ScopeTenant}
	}
	if c.Tenant >= l.PerTenant {
		return Decision{Reason: ReasonCeilingFull, Scope: ScopeTenant}
	}
	if c.Principal >= l.PerPrincipal {
		return Decision{Reason: ReasonCeilingFull, Scope: ScopePrincipal}
	}
	return Decision{Admitted: true}
}

// Expired is true when the hold made at `made` is void at `now`: at its maximum age or later, or dated after now (clock skew never extends a hold).
func Expired(l Limits, made, now time.Time) bool {
	if l.MaxAge <= 0 || made.After(now) {
		return true
	}
	return now.Sub(made) >= l.MaxAge
}
