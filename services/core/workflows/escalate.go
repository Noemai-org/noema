package workflows

import (
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/workflow"
)

// Workflow names and statuses of the escalate case (the pack's escalation graph: create the case, then route it).
const (
	EscalateWorkflowName = "EscalateCase"

	// StatusAwaitingVerification: both writes were acknowledged. Execution never says succeeded; Outcome's verdict
	// (OUT-01, not built) is what turns an acknowledgement into ACHIEVED.
	StatusAwaitingVerification = "AWAITING_VERIFICATION"
	// StatusVerified: every write was verified by its key and Outcome's verdict for each is ACHIEVED (A1255, item 2e). Only a case that records the investigation evidence ends here.
	StatusVerified = "VERIFIED"
	// StatusStopped: the case did not go on to the next write. Reason says why.
	StatusStopped = "STOPPED"
)

// Reasons for StatusStopped. After any of them nothing further is written: an unknown or refused write goes to
// verify-by-key and Trust, never to a Temporal retry (REQ-EXE-006, REQ-RCV-002).
const (
	ReasonCreateVoid            = "CREATE_GRANT_VOID"
	ReasonCreateReplay          = "CREATE_GRANT_ALREADY_SPENT"
	ReasonCreateNotAcknowledged = "CREATE_NOT_ACKNOWLEDGED"
	ReasonCaseNotReadable       = "CASE_NOT_READABLE_AFTER_CREATE"
	ReasonRouteGrantRefused     = "ROUTE_GRANT_NOT_ISSUED"
	ReasonRouteVoid             = "ROUTE_GRANT_VOID"
	ReasonRouteReplay           = "ROUTE_GRANT_ALREADY_SPENT"
	ReasonRouteNotAcknowledged  = "ROUTE_NOT_ACKNOWLEDGED"

	// The reasons of the case that records the investigation evidence (A1255). A write whose receipt is not an acknowledgement is not retried: its outcome is verified by its key, and
	// only ACHIEVED goes on. NOT_ACHIEVED covers every other verdict and a verification that could not be read.
	ReasonCreateNotAchieved   = "CREATE_NOT_ACHIEVED"
	ReasonEvidenceGrantRefuse = "EVIDENCE_GRANT_NOT_ISSUED"
	ReasonEvidenceVoid        = "EVIDENCE_GRANT_VOID"
	ReasonEvidenceReplay      = "EVIDENCE_GRANT_ALREADY_SPENT"
	ReasonEvidenceNotAchieved = "EVIDENCE_NOT_ACHIEVED"
	ReasonRouteNotAchieved    = "ROUTE_NOT_ACHIEVED"
)

// VerdictAchieved is the one Outcome verdict that lets the case go on to its next write.
const VerdictAchieved = "ACHIEVED"

// EscalateInput starts the case. CreateGrantID is a grant Trust already issued for the create. The timeouts come
// from configuration (REQ-OPS-003); the workflow refuses to start without them rather than choosing one.
type EscalateInput struct {
	TenantID      string
	CorrelationID string
	CreateGrantID string
	PlannedQueue  string
	// DispositionDecisionID is the ESCALATE disposition decision this case follows, as the Recorder returned it when the escalation was recorded (A534, A539; REQ-TRU-010). Plain data:
	// the workflow only hands it to the route grant request. Optional: when it is absent the route issuer re-reads it from the Record by correlation (recovery, INV-30).
	DispositionDecisionID string
	// RecordEvidence makes the case the one of A1255: create, then record the investigation evidence, then route, each write on its own grant from Trust, and each write verified by its key
	// before the next (an unknown outcome is never retried). Production starts every case with it set; false is the earlier create-and-route case.
	RecordEvidence bool
	// ActivityTimeout bounds one activity; it must exceed the dispatch timeout of the capability descriptor.
	ActivityTimeout time.Duration
	// InvestigationID is the investigation the case hands off (RCV-06, gap 4, A1434). When it is set, every end of the case (verified, stopped for any reason, or failed) asks EndEscalation for its
	// move from ESCALATING to ESCALATED, which happens only when Outcome verified that the handoff arrived (A1869); otherwise it stays ESCALATING until the watch's sweep finds the proof. The move says nothing of the case: the Record's own RECEIPT and VERDICT events say what each write
	// did (AGENT-21). Empty moves nothing.
	InvestigationID string
	// MaxDispatchesPerKey is the configured recovery budget of one logical write, the number the run of an ordinary write has: how many grants one step may present before it stops (redecide.go). A
	// case started without it (an earlier history) presents one, as before.
	MaxDispatchesPerKey int
}

// EndRequest asks for the move of the case's investigation to ESCALATED, if its handoff was verified: the tenant, the correlation and the investigation of the case's input, and nothing of its result.
type EndRequest struct {
	TenantID        string
	CorrelationID   string
	InvestigationID string
}

// GrantRun is what one ExecuteGrant reports: the controller's outcome, without interpretation.
type GrantRun struct {
	GrantID        string
	Void           string // the void reason, when the grant was void
	Replayed       bool   // the grant was already spent; nothing was done
	Raced          bool   // another writer wrote this attempt's receipt first
	ReceiptID      string
	State          string // the Execution Receipt state
	TransportClass string
	RawCode        string
	ExternalAck    string
	IdempotencyKey string
	Attempt        int64
}

// Acknowledged is true only for a receipt the target acknowledged.
func (g GrantRun) Acknowledged() bool { return g.ReceiptID != "" && g.State == "ACKNOWLEDGED" }

// CaseView is the read-back of the created case: its identity and the version token the route is conditional on.
type CaseView struct {
	CaseID       string
	Reference    string
	Status       string
	OwnerQueue   string
	VersionToken string
}

// RouteGrantRequest is the ask to Trust for the route grant: the case and the version token read back.
type RouteGrantRequest struct {
	TenantID        string
	CorrelationID   string
	CaseID          string
	VersionToken    string
	PlannedQueue    string
	CreateReceiptID string
	// DispositionDecisionID is the workflow input's, passed through unchanged; empty when the input had none.
	DispositionDecisionID string
	// Step is the graph step the grant is for: the evidence step or the route step. The route step is the default.
	Step string
}

// VerifyRequest is the ask for the verdict of one write: the grant, the correlation and the disposition the case follows.
type VerifyRequest struct {
	TenantID              string
	CorrelationID         string
	GrantID               string
	DispositionDecisionID string
}

// The steps of a grant request. StepCreate is the first one, whose first grant comes with the input.
const (
	StepCreate   = "create_escalation_case"
	StepEvidence = "record_investigation_evidence"
	StepRoute    = "route_to_internal_owner"
)

// handoffInput is EscalateInput under the word the code uses since A1950.
type handoffInput = EscalateInput

// EscalateResult is the workflow's report. It is a convenience: the authoritative state is in Postgres (INV-30).
type EscalateResult struct {
	Status       string
	Reason       string
	Create       GrantRun
	ReadBack     *CaseView
	RouteGrantID string
	Route        *GrantRun
	// The case that records the evidence (A1255): the evidence write's grant and run, and the Outcome verdict of each write by its step name.
	EvidenceGrantID string
	Evidence        *GrantRun
	Verdicts        map[string]string
}

// EscalateCase runs the escalate case: ExecuteGrant for the create, ReadBackCase by the receipt's idempotency
// key, IssueRouteGrant with the version token, ExecuteGrant for the route. It does no I/O: every effect is an
// activity (INV-30). It stops at the first write that is not acknowledged.
func EscalateCase(ctx workflow.Context, in EscalateInput) (EscalateResult, error) {
	if in.ActivityTimeout <= 0 || in.TenantID == "" || in.CreateGrantID == "" || in.PlannedQueue == "" {
		return EscalateResult{}, errors.New("workflows: EscalateCase needs a tenant, a create grant, a queue and an activity timeout")
	}
	res, err := runSteps(ctx, in)
	if in.InvestigationID == "" {
		return res, err
	}
	// Gap 4 (A1434, A1869): every end asks for the hand-off, after the last write of the case. One attempt (D8): an end that could not be asked fails the workflow. A handoff that is not verified is
	// no failure: moved is false and the investigation stays ESCALATING. The case's own error, when there is one, is the one reported.
	var moved bool
	endErr := workflow.ExecuteActivity(writeOptions(ctx, in.ActivityTimeout), "EndEscalation",
		EndRequest{TenantID: in.TenantID, CorrelationID: in.CorrelationID, InvestigationID: in.InvestigationID}).Get(ctx, &moved)
	if err != nil {
		return res, err
	}
	if endErr != nil {
		return res, fmt.Errorf("workflows: EndEscalation: %w", endErr)
	}
	return res, nil
}

// runSteps is the case itself; EscalateCase checks its input and ends it.
func runSteps(ctx workflow.Context, in EscalateInput) (EscalateResult, error) {
	var res EscalateResult
	req := RouteGrantRequest{TenantID: in.TenantID, CorrelationID: in.CorrelationID, PlannedQueue: in.PlannedQueue, DispositionDecisionID: in.DispositionDecisionID, Step: StepCreate}
	create, err := runDecided(ctx, in, in.CreateGrantID, "IssueCreateGrant", req)
	if err != nil {
		return res, err
	}
	res.Create = create
	if in.RecordEvidence {
		if reason := verifiedStop(ctx, in, &res, StepCreate, create, ReasonCreateVoid, ReasonCreateReplay, ReasonCreateNotAchieved); reason != "" {
			return stopped(res, reason), nil
		}
	} else if reason := stopReason(create, ReasonCreateVoid, ReasonCreateReplay, ReasonCreateNotAcknowledged); reason != "" {
		return stopped(res, reason), nil
	}

	var view CaseView
	if err := workflow.ExecuteActivity(readOptions(ctx, "ReadBackCase", in.ActivityTimeout), "ReadBackCase", in.TenantID, create.IdempotencyKey).Get(ctx, &view); err != nil {
		return stopped(res, ReasonCaseNotReadable), nil
	}
	res.ReadBack = &view

	req.CaseID, req.VersionToken, req.CreateReceiptID, req.Step = view.CaseID, view.VersionToken, create.ReceiptID, ""
	if in.RecordEvidence {
		req.Step = StepEvidence
		var evGrant string
		if err := workflow.ExecuteActivity(writeOptions(ctx, in.ActivityTimeout), "IssueEvidenceGrant", req).Get(ctx, &evGrant); err != nil {
			return stopped(res, ReasonEvidenceGrantRefuse), nil
		}
		ev, err := runDecided(ctx, in, evGrant, "IssueEvidenceGrant", req)
		if err != nil {
			return res, err
		}
		res.Evidence, res.EvidenceGrantID = &ev, ev.GrantID
		if reason := verifiedStop(ctx, in, &res, StepEvidence, ev, ReasonEvidenceVoid, ReasonEvidenceReplay, ReasonEvidenceNotAchieved); reason != "" {
			return stopped(res, reason), nil
		}
	}

	req.Step = StepRoute
	var routeGrant string
	if err := workflow.ExecuteActivity(writeOptions(ctx, in.ActivityTimeout), "IssueRouteGrant", req).Get(ctx, &routeGrant); err != nil {
		return stopped(res, ReasonRouteGrantRefused), nil
	}
	route, err := runDecided(ctx, in, routeGrant, "IssueRouteGrant", req)
	if err != nil {
		return res, err
	}
	res.Route, res.RouteGrantID = &route, route.GrantID
	if in.RecordEvidence {
		if reason := verifiedStop(ctx, in, &res, StepRoute, route, ReasonRouteVoid, ReasonRouteReplay, ReasonRouteNotAchieved); reason != "" {
			return stopped(res, reason), nil
		}
		res.Status = StatusVerified
		return res, nil
	}
	if reason := stopReason(route, ReasonRouteVoid, ReasonRouteReplay, ReasonRouteNotAcknowledged); reason != "" {
		return stopped(res, reason), nil
	}
	res.Status = StatusAwaitingVerification
	return res, nil
}

// verifiedStop decides whether the case goes on after one write of the evidence case (A1255, item 2e). A void or an already spent grant stops it with nothing done. Any other write, whatever
// its receipt says, is verified by its idempotency key (the write is never repeated: an unknown outcome is read, not retried, AGENT-08); only the verdict ACHIEVED goes on. The verdict is
// kept in the result under the step's name.
func verifiedStop(ctx workflow.Context, in EscalateInput, res *EscalateResult, step string, run GrantRun, void, replay, notAchieved string) string {
	switch {
	case run.Void != "":
		return void
	case run.Replayed:
		return replay
	}
	var verdict string
	err := workflow.ExecuteActivity(readOptions(ctx, "VerifyRead", in.ActivityTimeout), "VerifyRead",
		VerifyRequest{TenantID: in.TenantID, CorrelationID: in.CorrelationID, GrantID: run.GrantID, DispositionDecisionID: in.DispositionDecisionID}).Get(ctx, &verdict)
	if err != nil {
		verdict = "UNVERIFIED"
	}
	if res.Verdicts == nil {
		res.Verdicts = map[string]string{}
	}
	res.Verdicts[step] = verdict
	if verdict != VerdictAchieved {
		return notAchieved
	}
	return ""
}

func runGrant(ctx workflow.Context, in EscalateInput, grantID string) (GrantRun, error) {
	var run GrantRun
	if err := workflow.ExecuteActivity(writeOptions(ctx, in.ActivityTimeout), "ExecuteGrant", in.TenantID, grantID).Get(ctx, &run); err != nil {
		return GrantRun{GrantID: grantID}, fmt.Errorf("workflows: ExecuteGrant %s: %w", grantID, err)
	}
	return run, nil
}

func stopReason(g GrantRun, void, replay, notAcked string) string {
	switch {
	case g.Void != "":
		return void
	case g.Replayed:
		return replay
	case !g.Acknowledged():
		return notAcked
	}
	return ""
}

func stopped(res EscalateResult, reason string) EscalateResult {
	res.Status, res.Reason = StatusStopped, reason
	return res
}
