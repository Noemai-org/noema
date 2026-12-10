package controller

import (
	"context"
	"errors"
)

// FactReversal is the changed fact a revalidation names when the target's reversal has been observed (REQ-RES-004).
const FactReversal = "reversal_observed"

// ReversalReader reports whether the target's reversal is observed: a fresh reconciliation of the target classifies it COMPENSATION_CONFIRMED. An error means the read could not be made.
// The implementation is the composition's (it reads through Trust's reconciler); this package names no classification.
type ReversalReader interface {
	Reversed(ctx context.Context, tenantID, targetRef string) (bool, error)
}

// Precedence is the Revalidator of E7 with reversal precedence in front of an inner Revalidator (REQ-RES-004, US-13).
type Precedence struct {
	Inner                Revalidator
	Reversals            ReversalReader
	AllowedAfterReversal []string
}

var _ Revalidator = Precedence{}

// Revalidate implements Revalidator. A capability the pack allows after a reversal goes to the inner Revalidator alone. For any other capability the reversal is read first, fresh: a
// reversal read that cannot be made is an error (the controller voids the grant as REVALIDATION_UNAVAILABLE), never "not reversed"; an observed reversal is a changed fact (STATE_CHANGED)
// and the inner Revalidator is not asked; otherwise the inner Revalidator decides. A Precedence with no inner Revalidator or no reader is an error (INV-16).
func (p Precedence) Revalidate(ctx context.Context, g Grant, step PlanStep) (Revalidation, error) {
	if p.Inner == nil || p.Reversals == nil {
		return Revalidation{}, errors.New(errPrefix + "reversal precedence needs an inner revalidator and a reversal reader")
	}
	for _, c := range p.AllowedAfterReversal {
		if c == step.CapabilityID {
			return p.Inner.Revalidate(ctx, g, step)
		}
	}
	reversed, err := p.Reversals.Reversed(ctx, g.TenantID, g.TargetRef)
	if err != nil {
		return Revalidation{}, err
	}
	if reversed {
		return Revalidation{Passed: false, ChangedFacts: []string{FactReversal}}, nil
	}
	return p.Inner.Revalidate(ctx, g, step)
}
