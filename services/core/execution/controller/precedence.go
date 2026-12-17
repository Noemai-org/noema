package controller

import (
	"context"
	"errors"
)

// FactCompensation is the changed fact a revalidation names when the target's compensation has been observed (REQ-RES-004). Its value is the one the Record already stores in changed_fact; NEU-04 keeps the stored value and renames the code around it.
const FactCompensation = "reversal_observed"

// CompensationReader reports whether the target's compensation is observed: a fresh reconciliation of the target classifies it COMPENSATION_CONFIRMED. An error means the read could not be made.
// The implementation is the composition's (it reads through Trust's reconciler); this package names no classification.
type CompensationReader interface {
	Compensated(ctx context.Context, tenantID, targetRef string) (bool, error)
}

// Precedence is the Revalidator of E7 with compensation precedence in front of an inner Revalidator (REQ-RES-004, US-13).
type Precedence struct {
	Inner                    Revalidator
	Compensations            CompensationReader
	AllowedAfterCompensation []string
}

var _ Revalidator = Precedence{}

// Revalidate implements Revalidator. A capability the pack allows after a compensation goes to the inner Revalidator alone. For any other capability the compensation is read first, fresh: a
// compensation read that cannot be made is an error (the controller voids the grant as REVALIDATION_UNAVAILABLE), never "not compensated"; an observed compensation is a changed fact (STATE_CHANGED)
// and the inner Revalidator is not asked; otherwise the inner Revalidator decides. A Precedence with no inner Revalidator or no reader is an error (INV-16).
func (p Precedence) Revalidate(ctx context.Context, g Grant, step PlanStep) (Revalidation, error) {
	if p.Inner == nil || p.Compensations == nil {
		return Revalidation{}, errors.New(errPrefix + "compensation precedence needs an inner revalidator and a compensation reader")
	}
	for _, c := range p.AllowedAfterCompensation {
		if c == step.CapabilityID {
			return p.Inner.Revalidate(ctx, g, step)
		}
	}
	compensated, err := p.Compensations.Compensated(ctx, g.TenantID, g.TargetRef)
	if err != nil {
		return Revalidation{}, err
	}
	if compensated {
		return Revalidation{Passed: false, ChangedFacts: []string{FactCompensation}}, nil
	}
	return p.Inner.Revalidate(ctx, g, step)
}
