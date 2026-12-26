package workflows

import (
	"context"
	"errors"
)

// GrantExecutor runs the spend-and-dispatch protocol for one grant and reports its outcome (execution/controller).
type GrantExecutor interface {
	ExecuteGrant(ctx context.Context, tenantID, grantID string) (GrantRun, error)
}

// CaseReader reads the case an idempotency key created, with its version token. It returns an error unless the
// answer is complete and names exactly one case: absence is never concluded from an incomplete answer.
type CaseReader interface {
	ReadCaseByKey(ctx context.Context, tenantID, idempotencyKey string) (CaseView, error)
}

// RouteGrantIssuer asks Trust for a grant for the route. Trust is not built in this slice; the test supplies a
// stand-in that signs with a synthetic key. The workflow never signs a grant itself (the four powers stay separate).
type RouteGrantIssuer interface {
	IssueRouteGrant(ctx context.Context, req RouteGrantRequest) (grantID string, err error)
}

// EvidenceGrantIssuer asks Trust for the grant of the investigation-evidence write (A1255, item 2d). The packet it carries is the sealed snapshot's hash, which Trust reads from the Record.
type EvidenceGrantIssuer interface {
	IssueEvidenceGrant(ctx context.Context, req RouteGrantRequest) (grantID string, err error)
}

// GrantVerifier asks Outcome for the verdict of one grant's write, by the write's idempotency key (A1255, item 2e). It returns one of the four verdicts or an error; it never writes.
type GrantVerifier interface {
	VerifyGrant(ctx context.Context, req VerifyRequest) (verdict string, err error)
}

// InvestigationEnds moves the case's investigation from ESCALATING to ESCALATED once its handoff was verified (gap 4, A1434; A1869). moved is false when it was not, and when the investigation is no
// longer ESCALATING (an end or the watch's sweep already made the move): nothing is written then.
type InvestigationEnds interface {
	EndEscalation(ctx context.Context, req EndRequest) (moved bool, err error)
}

// HandoffActivities is EscalateActivities under the word the code uses since A1950; Temporal knows the activities by their methods' names, which stay (A1859).
type HandoffActivities = EscalateActivities

// EscalateActivities holds the ports the activities call. Register it with a Temporal worker: its methods are the
// activities named in the Activities table.
type EscalateActivities struct {
	Executor GrantExecutor
	Reader   CaseReader
	Issuer   RouteGrantIssuer
	// Evidence and Verifier serve the case that records the investigation evidence (EscalateInput.RecordEvidence). Without them that case stops at the first activity that needs one.
	Evidence EvidenceGrantIssuer
	Verifier GrantVerifier
	// Ends serves a case whose input names its investigation (EscalateInput.InvestigationID). Without it such a case fails at its end.
	Ends InvestigationEnds
	// Create serves a case whose first grant was voided before anything was dispatched (redecide.go). Without it the void stands and the case stops.
	Create CreateGrantIssuer
}

// ExecuteGrant is the write activity of E1 to E11 for one grant. It never retries (D8).
func (a *EscalateActivities) ExecuteGrant(ctx context.Context, tenantID, grantID string) (GrantRun, error) {
	if a.Executor == nil {
		return GrantRun{}, errors.New("workflows: no executor")
	}
	return a.Executor.ExecuteGrant(ctx, tenantID, grantID)
}

// ReadBackCase is the read activity that finds the created case by the receipt's idempotency key.
func (a *EscalateActivities) ReadBackCase(ctx context.Context, tenantID, idempotencyKey string) (CaseView, error) {
	if a.Reader == nil {
		return CaseView{}, errors.New("workflows: no case reader")
	}
	return a.Reader.ReadCaseByKey(ctx, tenantID, idempotencyKey)
}

// IssueRouteGrant asks Trust for the route grant, bound to the version token that was read back.
func (a *EscalateActivities) IssueRouteGrant(ctx context.Context, req RouteGrantRequest) (string, error) {
	if a.Issuer == nil {
		return "", errors.New("workflows: no grant issuer")
	}
	return a.Issuer.IssueRouteGrant(ctx, req)
}

// IssueEvidenceGrant asks Trust for the grant of the investigation-evidence write, bound to the case that was read back.
func (a *EscalateActivities) IssueEvidenceGrant(ctx context.Context, req RouteGrantRequest) (string, error) {
	if a.Evidence == nil {
		return "", errors.New("workflows: no evidence grant issuer")
	}
	return a.Evidence.IssueEvidenceGrant(ctx, req)
}

// VerifyRead is the read activity that asks Outcome for the verdict of a write by its key. It changes nothing in the enterprise.
func (a *HandoffActivities) VerifyRead(ctx context.Context, req VerifyRequest) (string, error) {
	if a.Verifier == nil {
		return "", errors.New("workflows: no verifier")
	}
	return a.Verifier.VerifyGrant(ctx, req)
}

// EndEscalation is the write activity that hands the case's investigation off. It never retries (D8).
func (a *EscalateActivities) EndEscalation(ctx context.Context, req EndRequest) (bool, error) {
	if a.Ends == nil {
		return false, errors.New("workflows: no investigation ends")
	}
	return a.Ends.EndEscalation(ctx, req)
}
