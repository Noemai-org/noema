package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// wire_worker_ports.go: the route issuer of the escalation workflow (STM-04; REQ-EXE-006, REQ-SEC-005; INV-03, INV-30). The issuer asks Trust and returns the grant Trust recorded.
// Nothing here mints a grant: the route step is its own action decision (PERD 23.1, A335), made by Trust (INV-03). The worker's activities are built once, by the composition
// (compose_workeracts.go, buildComposedWorker); there is no second worker (A2194).

var (
	// ErrRouteGrantRefused is what the route issuer returns when Trust did not allow the route, or answered outside its contract.
	ErrRouteGrantRefused = errors.New("worker: Trust did not issue the route grant")
)

// RouteDecision is the ask to Trust for the route step as its own action decision on one capability, bound to the case and the owner queue. The version token is not here: Execution
// reads it fresh at dispatch; nor is the create receipt: the case ID comes from the verified create outcome.
type RouteDecision struct {
	TenantID, CorrelationID, CaseID, OwnerQueue, CapabilityID string
	// DispositionDecisionID is the ESCALATE disposition the route step follows (A534, A539), from the workflow's input; empty when the input had none. Trust's adapter re-reads it from the
	// Record by correlation then. The intake alone decides whether it is recorded on the decision (A562).
	DispositionDecisionID string
}

// RouteDecisionResult is Trust's answer: the outcome, the Decision Record Trust wrote before it answered and the grants it issued with it.
type RouteDecisionResult struct {
	Outcome    string
	DecisionID string
	GrantIDs   []string
}

// RouteDecider is Trust as the issuer sees it. The composition supplies the implementation over the intake (trust/intake) and its Planner and Recorder adapters; the issuer imports
// none of them.
type RouteDecider interface {
	DecideRoute(ctx context.Context, d RouteDecision) (RouteDecisionResult, error)
}

type routeGrantIssuer struct{ trust RouteDecider }

// newRouteGrantIssuer returns the workflow's RouteGrantIssuer over Trust. It refuses to be built without Trust.
func newRouteGrantIssuer(d RouteDecider) (workflows.RouteGrantIssuer, error) {
	if d == nil {
		return nil, errors.New("cmd/core: the route grant issuer needs Trust (a RouteDecider)")
	}
	return routeGrantIssuer{trust: d}, nil
}

// IssueRouteGrant asks Trust to decide the route capability for the case and returns the one grant that decision carries. Anything but an ALLOW with a decision and exactly one grant is
// no grant (INV-01: the answer is Trust's, never guessed). A request that does not name what the grant binds is refused before Trust is asked.
func (i routeGrantIssuer) IssueRouteGrant(ctx context.Context, req workflows.RouteGrantRequest) (string, error) {
	for name, v := range map[string]string{"tenant": req.TenantID, "correlation": req.CorrelationID, "case": req.CaseID, "version token": req.VersionToken, "owner queue": req.PlannedQueue} {
		if v == "" {
			return "", fmt.Errorf("%w: the request does not name its %s", ErrRouteGrantRefused, name)
		}
	}
	res, err := i.trust.DecideRoute(ctx, RouteDecision{TenantID: req.TenantID, CorrelationID: req.CorrelationID, CaseID: req.CaseID,
		OwnerQueue: req.PlannedQueue, CapabilityID: bridge.CapRouteToInternalOwner, DispositionDecisionID: req.DispositionDecisionID})
	if err != nil {
		return "", fmt.Errorf("worker: Trust route decision: %w", err)
	}
	switch {
	case res.Outcome != string(contracts.EnumsV1DecisionOutcomeALLOW):
		return "", fmt.Errorf("%w: the outcome is not ALLOW", ErrRouteGrantRefused)
	case res.DecisionID == "":
		return "", fmt.Errorf("%w: an ALLOW with no recorded decision", ErrRouteGrantRefused)
	case len(res.GrantIDs) != 1 || !strings.HasPrefix(res.GrantIDs[0], "grt_") || len(res.GrantIDs[0]) == len("grt_"):
		return "", fmt.Errorf("%w: an ALLOW must carry exactly one grant", ErrRouteGrantRefused)
	}
	return res.GrantIDs[0], nil
}
