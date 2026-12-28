package brake

import (
	"errors"
	"fmt"
	"regexp"
)

var (
	capabilityKey = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	principalKey  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
)

// Kind is a scope's kind. The order TENANT, CAPABILITY, PRINCIPAL is the fixed lock order (A835).
type Kind string

const (
	Tenant     Kind = "TENANT"
	Capability Kind = "CAPABILITY"
	Principal  Kind = "PRINCIPAL"
)

// Scope is one engageable scope. A Tenant scope has no key.
type Scope struct {
	Kind Kind
	Key  string
}

// ErrScope is a scope that is not well formed.
var ErrScope = errors.New("brake: scope is not well formed")

// Parse validates a scope: a known kind, no key for TENANT, a key in the grammar for the others (the principal grammar is the Record actor name part).
func Parse(kind, key string) (Scope, error) {
	switch Kind(kind) {
	case Tenant:
		if key != "" {
			return Scope{}, fmt.Errorf("%w: a tenant scope has no key", ErrScope)
		}
	case Capability:
		if !capabilityKey.MatchString(key) {
			return Scope{}, fmt.Errorf("%w: capability key", ErrScope)
		}
	case Principal:
		if !principalKey.MatchString(key) {
			return Scope{}, fmt.Errorf("%w: principal key", ErrScope)
		}
	default:
		return Scope{}, fmt.Errorf("%w: unknown kind", ErrScope)
	}
	return Scope{Kind: Kind(kind), Key: key}, nil
}

// LockOrder returns the scopes a spend checks, in the fixed order: the tenant, then the capability, then the principal.
func LockOrder(capabilityID, principalID string) []Scope {
	return []Scope{{Kind: Tenant}, {Kind: Capability, Key: capabilityID}, {Kind: Principal, Key: principalID}}
}

// Covers reports whether an engaged scope stops a spend of the capability by the principal.
func Covers(engaged Scope, capabilityID, principalID string) bool {
	switch engaged.Kind {
	case Tenant:
		return true
	case Capability:
		return engaged.Key == capabilityID
	case Principal:
		return engaged.Key == principalID
	}
	return false
}

// Engaged returns the first engaged scope, in lock order, that covers the spend ("" kind and false when none does).
func Engaged(engaged []Scope, capabilityID, principalID string) (Scope, bool) {
	for _, l := range LockOrder(capabilityID, principalID) {
		for _, e := range engaged {
			if e.Kind == l.Kind && Covers(e, capabilityID, principalID) {
				return e, true
			}
		}
	}
	return Scope{}, false
}
