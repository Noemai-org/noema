// Package operatorstop is the operator stop on the Trust side (TRU-14; R21, R30 of 2 Jan 2027, OD-P-429; REQ-TRU-010, REQ-SEC-006; INV-03, INV-12; A2409). OPERATOR_STOP is a core reason code of
// enums.v8, and a stop sits outside the four outcomes: a request it covers is refused before anything else is evaluated. Who: an operator holding operator.stop. Scope: the tenant (the existing kill
// switch), or a deployment or one operation where an EXE-12 brake of that scope exists; a scope with no brake is a named gap (ErrNoBrakeForScope), never a guess. Release: the same permission
// after a fresh sign-in; a stop never expires on its own, so nothing here reads a clock to decide a refusal.
package operatorstop

import (
	"errors"
	"time"
)

// ReasonOperatorStop is the core reason code of enums.v8.
const ReasonOperatorStop = "OPERATOR_STOP"

// Permission is the one permission that stops and releases.
const Permission = "operator.stop"

var (
	// ErrConfig is returned for a sign-in age that is not set: it has no default in code (AGENT-16, AGENT-28).
	ErrConfig = errors.New("operatorstop: the sign-in age is not set")
	// ErrNotPermitted is returned for an operator without operator.stop.
	ErrNotPermitted = errors.New("operatorstop: the operator does not hold operator.stop")
	// ErrSignInStale is returned for a release whose sign-in is older than the configured age, or has no time, or is in the future.
	ErrSignInStale = errors.New("operatorstop: a release needs a fresh sign-in")
	// ErrNoBrakeForScope is the named gap of R30: no EXE-12 brake matches the scope, so the stop of that scope is not built.
	ErrNoBrakeForScope = errors.New("operatorstop: no scoped brake exists for this scope")
)

// Config holds the Founder's value. SignInMaxAge has no default.
type Config struct{ SignInMaxAge time.Duration }

// Validate refuses a missing value.
func (c Config) Validate() error {
	if c.SignInMaxAge <= 0 {
		return ErrConfig
	}
	return nil
}

// Operator is the verified operator of the request: identity, permissions and the time of the sign-in all come from the verified token (INV-12), never from the body.
type Operator struct {
	ID          string
	Permissions []string
	SignedInAt  time.Time
}

func (o Operator) holds() bool {
	for _, p := range o.Permissions {
		if p == Permission {
			return true
		}
	}
	return false
}

// MayStop says whether the operator may engage a stop. A stop needs no fresh sign-in: stopping stays easy.
func MayStop(c Config, o Operator, _ time.Time) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if !o.holds() {
		return ErrNotPermitted
	}
	return nil
}

// MayRelease says whether the operator may release a stop: the same permission and a sign-in no older than the configured age.
func MayRelease(c Config, o Operator, now time.Time) error {
	if err := MayStop(c, o, now); err != nil {
		return err
	}
	if o.SignedInAt.IsZero() || o.SignedInAt.After(now) || now.Sub(o.SignedInAt) > c.SignInMaxAge {
		return ErrSignInStale
	}
	return nil
}

// Scope is where a stop applies.
type Scope string

// The scopes of R21.
const (
	ScopeTenant     Scope = "TENANT"
	ScopeDeployment Scope = "DEPLOYMENT"
	ScopeOperation  Scope = "OPERATION"
)

// BrakeKind is the EXE-12 brake kind that carries the scope, as the word of execution/brake (the packages do not import each other, INV boundary rules; a test reads the brake's own source). The
// tenant is the kill switch's kind, an operation is a capability's. A deployment has no brake: the named gap.
func BrakeKind(s Scope) (string, error) {
	switch s {
	case ScopeTenant:
		return "TENANT", nil
	case ScopeOperation:
		return "CAPABILITY", nil
	}
	return "", ErrNoBrakeForScope
}

// Engaged is a stop in force. Since is recorded for the operator's view; no decision reads it.
type Engaged struct {
	Scope Scope
	Key   string // the capability for ScopeOperation; empty for the tenant
	Since time.Time
}

// Decision is the result of the refusal-first check.
type Decision struct {
	Refused bool
	Reason  string
}

// Evaluate refuses the request when any engaged stop covers it. A tenant stop covers everything; an operation stop covers its own capability, and an operation stop that names none covers nothing.
func Evaluate(stops []Engaged, capabilityID string) Decision {
	for _, s := range stops {
		switch s.Scope {
		case ScopeTenant:
			return Decision{Refused: true, Reason: ReasonOperatorStop}
		case ScopeOperation:
			if s.Key != "" && s.Key == capabilityID {
				return Decision{Refused: true, Reason: ReasonOperatorStop}
			}
		}
	}
	return Decision{}
}
