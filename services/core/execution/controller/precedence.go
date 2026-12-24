package controller

import (
	"context"
	"errors"
	"slices"
)

// FactCompensation is the changed fact a revalidation names when the target's compensation has been observed (REQ-RES-004). Its value is the one the Record already stores in changed_fact; NEU-04 keeps the stored value and renames the code around it.
const FactCompensation = "reversal_observed"

// CompensationReader reports whether the target's compensation is observed: a fresh reconciliation of the target classifies it COMPENSATION_CONFIRMED. An error means the state could not be established.
// The implementation is the composition's (it reads through Trust's reconciler); this package names no classification.
type CompensationReader interface {
	Compensated(ctx context.Context, tenantID, targetRef string) (bool, error)
}

// Precedence is the Revalidator of E7 with compensation precedence in front of an inner Revalidator (REQ-RES-004, US-13).
// AllowedInDoubt is the capabilities the pack lists for a target whose state is in doubt (A1965).
type Precedence struct {
	Inner          Revalidator
	Compensations  CompensationReader
	AllowedInDoubt []string
}

var _ Revalidator = Precedence{}

// Revalidate implements Revalidator. The compensation is read first, fresh, for every capability. An observed one is a changed fact (STATE_CHANGED) and the inner Revalidator is not asked: no further
// write is made after it, whatever the pack lists (A1965). A state that cannot be established is an error (the controller voids the grant as REVALIDATION_UNAVAILABLE), never "not compensated",
// except for a capability the pack lists: a handoff step may go out while the state is in doubt. Otherwise the inner Revalidator decides. A Precedence with no inner Revalidator or no reader is an error (INV-16).
func (p Precedence) Revalidate(ctx context.Context, g Grant, step PlanStep) (Revalidation, error) {
	if p.Inner == nil || p.Compensations == nil {
		return Revalidation{}, errors.New(errPrefix + "compensation precedence needs an inner revalidator and a compensation reader")
	}
	compensated, err := p.Compensations.Compensated(ctx, g.TenantID, g.TargetRef)
	if compensated {
		return Revalidation{Passed: false, ChangedFacts: []string{FactCompensation}}, nil
	}
	if err != nil && !slices.Contains(p.AllowedInDoubt, step.CapabilityID) {
		return Revalidation{}, err
	}
	return p.Inner.Revalidate(ctx, g, step)
}
