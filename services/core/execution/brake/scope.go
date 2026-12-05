package brake

import "errors"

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
func Parse(kind, key string) (Scope, error) { return Scope{}, nil }

// LockOrder returns the scopes a spend checks, in the fixed order: the tenant, then the capability, then the principal.
func LockOrder(capabilityID, principalID string) []Scope { return nil }

// Covers reports whether an engaged scope stops a spend of the capability by the principal.
func Covers(engaged Scope, capabilityID, principalID string) bool { return false }

// Engaged returns the first engaged scope, in lock order, that covers the spend ("" kind and false when none does).
func Engaged(engaged []Scope, capabilityID, principalID string) (Scope, bool) { return Scope{}, false }
