package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/sandbox"
	trustheld "github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// heldDecider is the sandbox's HoldDecider on the confirmation store's decider (UI-08). It sends the exact decision and no observation, and it carries what the decider refuses as the sandbox's own refusal.
// Anything else is a fault and stays one: a fault is never an answer of "decided".
type heldDecider struct{ D opslistener.HeldDecider }

func (h heldDecider) DecideHold(ctx context.Context, tenant, token string, d sandbox.HoldDecision) error {
	_, err := h.D.Decide(ctx, tenant, token, opslistener.HeldDecision{Ref: d.Ref, Version: d.Version, Decision: d.Decision, Reason: d.Reason})
	var ref *modes.Refusal
	switch {
	case err == nil:
		return nil
	case errors.Is(err, trustheld.ErrStale), errors.Is(err, trustheld.ErrExpired), errors.Is(err, trustheld.ErrDecided):
		return sandbox.ErrHoldChanged
	case errors.Is(err, trustheld.ErrNotAllowed), errors.Is(err, trustheld.ErrMakerChecker), errors.Is(err, trustheld.ErrOverrideNotOffered):
		return sandbox.ErrNotAllowed
	case errors.Is(err, trustheld.ErrReason):
		return sandbox.ErrReasonInvalid
	case errors.Is(err, opslistener.ErrHeldNotFound):
		return sandbox.ErrHoldNotFound
	case errors.Is(err, operator.ErrInvalid), errors.Is(err, operator.ErrNotForThisRequest), errors.As(err, &ref):
		return sandbox.ErrStepUp
	}
	return err
}
