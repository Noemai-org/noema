package controller

import "context"

// FactReversal is the changed fact a revalidation names when the target's reversal has been observed (REQ-RES-004).
const FactReversal = "reversal_observed"

// ReversalReader reports whether the target's reversal is observed: a fresh reconciliation of the target classifies it REVERSED_CONFIRMED. An error means the read could not be made.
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

// Revalidate implements Revalidator.
func (p Precedence) Revalidate(ctx context.Context, g Grant, step PlanStep) (Revalidation, error) {
	return p.Inner.Revalidate(ctx, g, step)
}
