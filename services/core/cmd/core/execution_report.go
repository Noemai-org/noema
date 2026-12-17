package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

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
		r.log.Warn("execute did not dispatch", "void", string(out.Void), "slot_held", out.SlotHeld, "budget_spent", out.BudgetSpent, "replayed", out.Replayed, "raced", out.Raced,
			"connector_action", string(out.Connector.Action), "connector_reason", string(out.Connector.Reason))
	}
	return out, err
}

// reportingRevalidator logs a revalidation that did not pass or could not be made (diagnostic only, A1405): the names of the facts that changed (the pack's own revalidation read names, a fixed
// vocabulary) and the class of an error, never a value (AGENT-13). It changes no answer.
type reportingRevalidator struct {
	inner controller.Revalidator
	log   *slog.Logger
}

func (r reportingRevalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	rev, err := r.inner.Revalidate(ctx, g, step)
	if r.log != nil && (err != nil || !rev.Passed) {
		layers, leaf := errorLayers(err)
		bound, matches := "", 0
		for _, v := range g.TargetVersions {
			if v.ResourceRef == g.TargetRef {
				bound, matches = v.VersionToken, matches+1
			}
		}
		r.log.Warn("revalidation did not pass", "target_versions", len(g.TargetVersions), "target_version_matches", matches, "bound_token_form", tokenForm(bound), "passed", rev.Passed, "changed_facts", strings.Join(rev.ChangedFacts, ","), "declared_reads", strings.Join(step.RevalidationReads, ","),
			"error_class", fmt.Sprintf("%T", err), "error_layers", layers, "error_leaf_class", leaf)
	}
	return rev, err
}

// tokenForm is the shape of a version token and nothing of its value: "none", "hex64" (a SHA-256 in hex), "short" (at most 16 characters) or "other" (diagnostic only, A1405).
func tokenForm(t string) string {
	switch {
	case t == "":
		return "none"
	case len(t) == 64 && strings.Trim(t, "0123456789abcdef") == "":
		return "hex64"
	case len(t) <= 16:
		return "short"
	}
	return "other"
}
