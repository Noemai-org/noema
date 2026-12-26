package controller

import (
	"context"
	"errors"
	"slices"
)

// FactCompensation is the changed fact a revalidation names when the target's compensation has been observed (REQ-RES-004). Its value is the one the Record already stores in changed_fact; NEU-04 keeps the stored value and renames the code around it.
const FactCompensation = "reversal_observed"

// ErrTargetFrozen is wrapped in a CompensationReader's error when the fresh read shows a contradiction, which freezes the target (INV-20): then only AllowedFrozen may go on.
var ErrTargetFrozen = errors.New(errPrefix + "the target is frozen")

// ErrNoTargetReader is wrapped in a CompensationReader's error when nothing reads the target: the state was never asked for, which is a fault of the composition and not a doubt about the state.
var ErrNoTargetReader = errors.New(errPrefix + "nothing reads the target")

// CompensationReader reports whether the target's compensation is observed: a fresh reconciliation of the target classifies it COMPENSATION_CONFIRMED. An error means the state could not be established.
// The implementation is the composition's (it reads through Trust's reconciler); this package names no classification.
type CompensationReader interface {
	Compensated(ctx context.Context, tenantID, targetRef string) (bool, error)
}

// Precedence is the Revalidator of E7 with compensation precedence in front of an inner Revalidator (REQ-RES-004, US-13).
// AllowedFrozen is the capabilities the pack lists for a frozen target (INV-20, A2119), and AllowedInDoubt is those that may go on while the state is not known and the target is not frozen (A1965, A2048).
type Precedence struct {
	Inner          Revalidator
	Compensations  CompensationReader
	AllowedFrozen  []string
	AllowedInDoubt []string
}

var _ Revalidator = Precedence{}

// Revalidate implements Revalidator. The compensation is read first, fresh, for every capability. An observed one is a changed fact (STATE_CHANGED) and the inner Revalidator is not asked: no further
// write is made after it, whatever the pack lists (A1965). A state that cannot be established is an error (the controller voids the grant as REVALIDATION_UNAVAILABLE), never "not compensated",
// except for a capability that is allowed in that doubt: AllowedFrozen when the reader says the target is frozen, AllowedInDoubt when it does not. A target that nothing reads
// (ErrNoTargetReader) stops every capability: nothing was asked, so there is no doubt to act in. Otherwise the inner Revalidator decides. A Precedence with no inner Revalidator or no reader is an error (INV-16).
func (p Precedence) Revalidate(ctx context.Context, g Grant, step PlanStep) (Revalidation, error) {
	if p.Inner == nil || p.Compensations == nil {
		return Revalidation{}, errors.New(errPrefix + "compensation precedence needs an inner revalidator and a compensation reader")
	}
	compensated, err := p.Compensations.Compensated(ctx, g.TenantID, g.TargetRef)
	if compensated {
		return Revalidation{Passed: false, ChangedFacts: []string{FactCompensation}}, nil
	}
	allowed := p.AllowedInDoubt
	if errors.Is(err, ErrTargetFrozen) {
		allowed = p.AllowedFrozen
	}
	if err != nil && (errors.Is(err, ErrNoTargetReader) || !slices.Contains(allowed, step.CapabilityID)) {
		return Revalidation{}, err
	}
	return p.Inner.Revalidate(ctx, g, step)
}
