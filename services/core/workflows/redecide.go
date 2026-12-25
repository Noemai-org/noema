package workflows

import (
	"context"
	"errors"

	"go.temporal.io/sdk/workflow"
)

// StepCreate is the first step of the case, the one whose first grant comes with the input.
const StepCreate = "create_escalation_case"

// CreateGrantIssuer asks Trust for a new grant for the case's first write, after the first one was voided with nothing dispatched (TRU-05; US-08, US-20). Trust decides; the port carries the answer.
type CreateGrantIssuer interface {
	IssueCreateGrant(ctx context.Context, req RouteGrantRequest) (grantID string, err error)
}

// IssueCreateGrant asks Trust to decide the case's first write again. It never retries (D8).
func (a *EscalateActivities) IssueCreateGrant(ctx context.Context, req RouteGrantRequest) (string, error) {
	return "", errors.New("workflows: not built")
}

// runDecided runs one step's grant.
func runDecided(ctx workflow.Context, in EscalateInput, grantID, activity string, req RouteGrantRequest) (GrantRun, error) {
	return runGrant(ctx, in, grantID)
}
