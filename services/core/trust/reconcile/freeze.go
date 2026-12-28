package reconcile

import "errors"

// ErrFrozen is returned when a capability is not allowed on a frozen target (REQ-RES-002).
var ErrFrozen = errors.New("reconcile: the target is frozen for this capability")

// FreezeGate knows which capabilities a pack allows while a target is frozen by CONTRADICTORY_STATE. The list is pack
// data (the descriptor's allowed_under_freeze); this package holds none.
type FreezeGate struct{ allowed map[string]bool }

// NewFreezeGate builds a gate from the capability IDs the pack allows under a freeze.
func NewFreezeGate(allowed []string) FreezeGate {
	g := FreezeGate{allowed: map[string]bool{}}
	for _, id := range allowed {
		g.allowed[id] = true
	}
	return g
}

// WriteFreeze is the freeze of a target for writes, and the capabilities that may still write to it. The reconciler says a contradiction freezes (INV-20). A confirmed compensation freezes the target
// too (A789), and then no capability is allowed, whatever the pack lists: no further write is made after it (A1965, REQ-RES-004). This is the derived freeze, which holds while the classification does.
func WriteFreeze(c Classification, frozen bool, allowed []string) (bool, []string) {
	if c == CompensationConfirmed {
		return true, nil
	}
	return frozen, allowed
}

// Permission is the proof that a grant may be built for a capability on a target. Its only constructor is
// FreezeGate.Permit, its fields are unexported, and its zero value is invalid, so a grant constructor that requires a
// Permission cannot be called for a frozen target and a non-allowed capability.
type Permission struct {
	capability string
	target     string // empty for a permission from Permit, which names no target and so opens no grant
	valid      bool
}

// Permit returns a Permission unless the target is frozen and the capability is not allowed under a freeze.
func (g FreezeGate) Permit(frozen bool, capability string) (Permission, error) {
	if capability == "" || (frozen && !g.allowed[capability]) {
		return Permission{}, ErrFrozen
	}
	return Permission{capability: capability, valid: true}, nil
}

// ErrNoTarget is returned when a permission is asked for without naming the target it is for.
var ErrNoTarget = errors.New("reconcile: a permission must name its target")

// PermitTarget is Permit for one named target: the Permission carries the target, so a grant constructor can check that the proof was obtained for
// the very target the grant is for (a permission obtained for one target must not open a grant for another). The caller supplies frozen from the
// reconciliation result for that same target.
func (g FreezeGate) PermitTarget(frozen bool, capability, target string) (Permission, error) {
	if target == "" {
		return Permission{}, ErrNoTarget
	}
	p, err := g.Permit(frozen, capability)
	if err != nil {
		return Permission{}, err
	}
	p.target = target
	return p, nil
}

// ErrWaiting is returned when the reconciliation waits inside a convergence window: no write is allowed, not even one a freeze allows (A642).
var ErrWaiting = errors.New("reconcile: the reconciliation waits inside a convergence window; no write is allowed")

// PermitResult is PermitTarget for a reconciliation result: inside a convergence window nothing is permitted, and from the window's end the freeze's
// own allow-list applies. The target is always required.
func (g FreezeGate) PermitResult(res Result, capability, target string) (Permission, error) {
	if target == "" {
		return Permission{}, ErrNoTarget
	}
	if res.Waiting() {
		return Permission{}, ErrWaiting
	}
	return g.PermitTarget(res.Frozen(), capability, target)
}

// Valid reports whether the Permission came from Permit.
func (p Permission) Valid() bool { return p.valid }

// Capability is the capability the Permission was issued for.
func (p Permission) Capability() string { return p.capability }

// Target is the target the Permission was issued for; empty for a Permission from Permit.
func (p Permission) Target() string { return p.target }
