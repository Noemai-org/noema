package main

// compose_redecide.go wires the second decision of a handoff's first write (TRU-05; US-08, US-20; REQ-TRU-005, REQ-RCV-001; INV-01, INV-03). The other two steps already ask Trust from inside the
// case (evidenceGrantIssuer, routeGrantIssuer); the first is decided before the case starts, so a case whose first grant was voided needs this port to ask the same question again.

import (
	"context"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// createGrantIssuer asks Trust for the step escalationStart asked for: the same capability after the same disposition. Trust reads and seals a fresh snapshot first (A1258) and decides under the
// policy in force, so the answer is a new decision with a new grant and never the voided one.
type createGrantIssuer struct {
	trust      stepDecider
	capability string // the pack's, by the step binding
}

var _ workflows.CreateGrantIssuer = createGrantIssuer{}

// IssueCreateGrant implements workflows.CreateGrantIssuer. Anything but an ALLOW with a decision and exactly one grant is no grant (INV-01).
func (i createGrantIssuer) IssueCreateGrant(ctx context.Context, req workflows.RouteGrantRequest) (string, error) {
	for name, v := range map[string]string{"tenant": req.TenantID, "correlation": req.CorrelationID, "disposition": req.DispositionDecisionID, "capability": i.capability} {
		if v == "" {
			return "", fmt.Errorf("%w: the request does not name its %s", ErrRouteGrantRefused, name)
		}
	}
	res, err := i.trust.DecideStep(ctx, trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: req.TenantID, CorrelationID: req.CorrelationID, CapabilityID: i.capability},
		DispositionDecisionID: req.DispositionDecisionID})
	if err != nil {
		return "", fmt.Errorf("worker: Trust's second decision on the create: %w", err)
	}
	switch {
	case res.Outcome != string(contracts.EnumsV1DecisionOutcomeALLOW):
		return "", fmt.Errorf("%w: the outcome is not ALLOW", ErrRouteGrantRefused)
	case res.DecisionID == "" || len(res.GrantIDs) != 1 || !strings.HasPrefix(res.GrantIDs[0], "grt_") || len(res.GrantIDs[0]) == len("grt_"):
		return "", fmt.Errorf("%w: an ALLOW must carry a decision and exactly one grant", ErrRouteGrantRefused)
	}
	return res.GrantIDs[0], nil
}

// plugCreateGrants gives the worker's activities the issuer. Without activities or without Trust it changes nothing: a case whose first grant is voided then stops, as it did.
func plugCreateGrants(acts *workflows.EscalateActivities, steps plannedSteps) {
	if acts != nil && steps.trust != nil {
		acts.Create = createGrantIssuer{trust: steps.trust, capability: steps.create}
	}
}
