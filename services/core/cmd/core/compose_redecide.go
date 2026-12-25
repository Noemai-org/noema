package main

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/workflows"
)

// createGrantIssuer asks Trust for the grant of a case's first write again.
type createGrantIssuer struct{ trust stepDecider }

var _ workflows.CreateGrantIssuer = createGrantIssuer{}

// IssueCreateGrant implements workflows.CreateGrantIssuer.
func (i createGrantIssuer) IssueCreateGrant(context.Context, workflows.RouteGrantRequest) (string, error) {
	return "", fmt.Errorf("%w: not built", ErrRouteGrantRefused)
}

// plugCreateGrants gives the worker's activities the issuer.
func plugCreateGrants(*workflows.EscalateActivities, stepDecider) {}
