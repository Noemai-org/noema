package main

import (
	"context"
	"log/slog"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// reportingController logs why an Execute did not dispatch (diagnostic only, A1405): the void reason or the held-slot code, which are fixed codes, and no identifier or value (AGENT-13).
// It changes no answer: the outcome and the error are the inner controller's, unchanged.
type reportingController struct {
	inner interface {
		Execute(ctx context.Context, tenantID, grantID string) (controller.Outcome, error)
	}
	log *slog.Logger
}

func (r reportingController) Execute(ctx context.Context, tenantID, grantID string) (controller.Outcome, error) {
	out, err := r.inner.Execute(ctx, tenantID, grantID)
	if err == nil && r.log != nil && (out.Void != "" || out.SlotHeld != "" || out.BudgetSpent || out.Replayed || out.Raced) {
		r.log.Warn("execute did not dispatch", "void", string(out.Void), "slot_held", out.SlotHeld, "budget_spent", out.BudgetSpent, "replayed", out.Replayed, "raced", out.Raced)
	}
	return out, err
}
