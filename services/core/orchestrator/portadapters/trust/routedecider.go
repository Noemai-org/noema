package trustport

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// MatterFact is the fact of a step that names the open case it acts on. It is the step's own, never a slot of the intent.
const MatterFact = "case_id"

// ErrRouteRequest is returned for a route request that does not name what the decision needs.
var ErrRouteRequest = errors.New("trustport: the route request is incomplete")

// StepEvaluator is the intake's continuation entry (trust/intake.Service.EvaluateStep).
type StepEvaluator interface {
	EvaluateStep(ctx context.Context, r intake.ContinuationRequest) (intake.Result, error)
}

// RouteScope is what the route decision needs besides the worker's own request: the session and the intent the case was admitted under.
type RouteScope struct {
	Session             intake.Session
	IntentRef           string
	EvidenceSnapshotID  string
	EvidenceUnavailable bool
	// IntentNode is the intent node of the admitted intent and EvidenceSetHash the hash of the sealed snapshot: the second is the evidence packet hash of the investigation-evidence step
	// (A1255, item 2d). Both are read from the Record's own rows by the scope reader and never come from a request.
	IntentNode      string
	EvidenceSetHash string
}

// RouteScopes finds the admitted session and intent of a correlation.
type RouteScopes interface {
	ScopeFor(ctx context.Context, tenantID, correlationID string, session intake.Session) (RouteScope, error)
}

// RouteRequest is what the worker asks the route step with (A504, interim): the identity of the ask (tenant, correlation, capability) and the two parameters of the step, CaseID and
// OwnerQueue, both bound inside the route step's parameter hash (the pack's graph: case_id is a fact, owner_queue a policy param). VersionToken is not here: Execution reads it fresh at
// dispatch. CreateReceiptID is not here: the case ID comes from the verified create outcome. Another field, if one is ever needed, goes inside the hash with a test, never outside it.
// OwnerQueue is the queue the worker planned; it is not a fact for Trust, whose queue is the winning PERMIT rule's param, and a dispatch to another queue is refused by the Controller's
// params binding. The composition (cmd/core) converts the worker's RouteDecision into this field by field.
//
// Session is the one other field (A625, A639; interim, relayed, not yet committed): the principal and role the investigation recorded at its start, read by the orchestrator with its
// own login and handed to Trust as typed data (TRU-12). It is identity, not a parameter: it selects no capability, target or hash input, and Trust reads nothing of the investigation (BD-05).
type RouteRequest struct {
	TenantID, CorrelationID, CaseID, OwnerQueue, CapabilityID string
	Session                                                   intake.Session
}

// StepRequest is a RouteRequest for any step of the escalation graph (A1255, items 2c and 2d). The route step's request keeps its own field set (A504, A639); what the other steps add is here:
// WithEvidencePacket asks that the step carry the sealed snapshot's hash as its evidence packet (read from the Record by the scope reader, never named by the caller), and
// DispositionDecisionID is the ESCALATE disposition the step follows, a link on the decision and not a parameter the hash binds. CaseID is optional here (the create step has none).
type StepRequest struct {
	RouteRequest
	WithEvidencePacket    bool
	DispositionDecisionID string
}

// RouteResult has the same fields, in the same order, as the worker's RouteDecisionResult.
type RouteResult struct {
	Outcome    string
	DecisionID string
	GrantIDs   []string
	// Reasons are the reason codes of a decision that is not an ALLOW (codes of the contract's vocabulary, never free text), for the caller's report; empty for an ALLOW.
	Reasons []string
	// StoppedAt is the last step of the evaluation's trace and how it ended (for example "10 FAILED"), for the caller's report; empty for an ALLOW.
	StoppedAt string
}

// EvidenceRefresher reads the transaction and the case lists again through the Evidence adapter and seals a new snapshot for the intent (A1258). The new snapshot is the newest of the
// correlation, which is the one the route scope names.
type EvidenceRefresher interface {
	Refresh(ctx context.Context, s intake.Session, intentRef string) error
}

// RouteDecider is the worker's Trust for the route step (STM-04; REQ-EXE-006, REQ-TRU-002; INV-03, INV-12, AGENT-08; A335, A363: interim, relayed, not yet committed). It asks the
// intake's continuation entry to decide the route capability as its own action decision, with the case id as the fact, under the session and intent of the stored admission, and
// returns what Trust recorded: it decides nothing and never makes a grant (INV-01). Runnable is the intake's Runnable port over the pack's graph.
type RouteDecider struct {
	Trust    StepEvaluator
	Scopes   RouteScopes
	Runnable intake.Runnable
	// Fresh is optional (A1258): when set, every step is decided on a fresh read, a new snapshot sealed for the same intent and correlation just before Trust is asked.
	Fresh EvidenceRefresher
	// Dispositions is the by-correlation read of the ESCALATE disposition, used when DecideRouteAfter is given none (A539). Optional: with none, an absent disposition stays absent.
	Dispositions Dispositions
	// Stopped, when set, is told of a step decision that is not an ALLOW and was not recorded: the outcome, where it stopped, the reason codes and the error behind it (A1310). The caller describes
	// the error by type and static text only.
	Stopped func(outcome, stoppedAt string, reasons []string, cause error)
}

// DecideRoute asks Trust for the route step. The queue the worker planned is not sent: the owner queue is a param of the winning PERMIT rule, read by Trust (a mismatch with the
// worker's dispatch fails at the Controller's params binding). An incomplete request, a scope of another tenant, a scope with no principal or intent, and an ALLOW that is not
// exactly one grant with a decision ID are errors with no grant. Any outcome other than ALLOW is returned as it is, with no decision ID and no grant.
func (d RouteDecider) DecideRoute(ctx context.Context, r RouteRequest) (RouteResult, error) {
	return d.DecideRouteAfter(ctx, r, "")
}

// DecideStep is the decision of any step of the escalation graph for the request (the create has no case id, the evidence step asks for the packet): DecideStepAfter with the request's own
// disposition.
func (d RouteDecider) DecideStep(ctx context.Context, r StepRequest) (RouteResult, error) {
	return d.DecideStepAfter(ctx, r.RouteRequest, r.DispositionDecisionID, r.WithEvidencePacket)
}

// DecideRouteAfter is DecideRoute for a route step that follows the ESCALATE disposition `dispositionDecisionID` (A534, A539), the one the workflow's input names. It is a separate
// argument and not a field of RouteRequest: the disposition is a link on the decision, not a parameter the step's hash binds, and the request holds only what the hash binds (A504).
// The intake alone decides whether it is recorded (A562: only a step of the escalation plan). With an empty id and a Dispositions port, the id is re-read from the Record by correlation
// (recovery, INV-30).
func (d RouteDecider) DecideRouteAfter(ctx context.Context, r RouteRequest, dispositionDecisionID string) (RouteResult, error) {
	if r.CaseID == "" {
		return RouteResult{}, ErrRouteRequest
	}
	return d.DecideStepAfter(ctx, r, dispositionDecisionID, false)
}

// DecideStepAfter is the same decision for any step of the escalation graph (A1255, item 2c and 2d): the case id is a fact only when the step has one (the create step has none), and the
// evidence packet is the sealed snapshot's hash only when the request asks for it. Everything else, and every refusal, is DecideRouteAfter's.
func (d RouteDecider) DecideStepAfter(ctx context.Context, r RouteRequest, dispositionDecisionID string, withEvidencePacket bool) (RouteResult, error) {
	res, err := d.decideStep(ctx, r, dispositionDecisionID, withEvidencePacket)
	if err != nil && d.Stopped != nil {
		d.Stopped("ERROR", "decide_step", nil, err) // A1310: a step that stopped on an error is reported like one that stopped on a decision, by the error's type and static text only
	}
	return res, err
}

func (d RouteDecider) decideStep(ctx context.Context, r RouteRequest, dispositionDecisionID string, withEvidencePacket bool) (RouteResult, error) {
	if d.Trust == nil || d.Scopes == nil || d.Runnable == nil {
		return RouteResult{}, ErrConfig
	}
	if r.TenantID == "" || r.CorrelationID == "" || r.CapabilityID == "" {
		return RouteResult{}, ErrRouteRequest
	}
	ctx = telemetry.WithCorrelation(ctx, r.CorrelationID) // every read of the step, the fresh one and Trust's own, screens its payloads onto this chain and is refused without it
	sc, err := d.Scopes.ScopeFor(ctx, r.TenantID, r.CorrelationID, r.Session)
	if err != nil {
		return RouteResult{}, fmt.Errorf("trustport: read the admitted scope: %w", err)
	}
	if sc.Session.TenantID != r.TenantID || sc.Session.PrincipalID == "" {
		return RouteResult{}, ErrSession
	}
	if sc.IntentRef == "" {
		return RouteResult{}, fmt.Errorf("%w: the admitted scope names no intent", ErrIntentRef)
	}
	if d.Fresh != nil {
		// A1258: the step is decided on a fresh read. The snapshot sealed before the create does not hold the case; the one sealed now does, and the scope names the newest one.
		if err := d.Fresh.Refresh(ctx, sc.Session, sc.IntentRef); err != nil {
			return RouteResult{}, fmt.Errorf("trustport: read and seal a fresh snapshot: %w", err)
		}
		if sc, err = d.Scopes.ScopeFor(ctx, r.TenantID, r.CorrelationID, r.Session); err != nil {
			return RouteResult{}, fmt.Errorf("trustport: read the admitted scope: %w", err)
		}
		if sc.Session.TenantID != r.TenantID || sc.Session.PrincipalID == "" || sc.IntentRef == "" {
			return RouteResult{}, ErrSession
		}
	}
	disposition, err := d.disposition(ctx, r, dispositionDecisionID)
	if err != nil {
		return RouteResult{}, err
	}
	facts := map[string]string{}
	if r.CaseID != "" {
		facts[MatterFact] = r.CaseID
	}
	packet := ""
	if withEvidencePacket {
		if sc.EvidenceSetHash == "" {
			return RouteResult{}, fmt.Errorf("%w: the sealed snapshot has no evidence hash", ErrNoRouteScope)
		}
		packet = sc.EvidenceSetHash
	}
	res, err := d.Trust.EvaluateStep(ctx, intake.ContinuationRequest{
		Request: intake.Request{Session: sc.Session, CorrelationID: r.CorrelationID, IntentRef: sc.IntentRef, EvidenceSnapshotID: sc.EvidenceSnapshotID,
			EvidenceUnavailable: sc.EvidenceUnavailable},
		CapabilityID:   r.CapabilityID,
		Facts:          facts,
		EvidencePacket: packet,
		Runnable:       d.Runnable,
		// The intake records it only on a step of the escalation plan (A562); it is not filtered again here.
		DispositionDecisionID: disposition,
	})
	if err != nil {
		return RouteResult{}, fmt.Errorf("trustport: evaluate the route step: %w", err)
	}
	outcome, err := OutcomeOf(res.Decision.Outcome())
	if err != nil {
		return RouteResult{}, err
	}
	if outcome != contracts.EnumsV1DecisionOutcomeALLOW {
		var reasons []string
		for _, r := range res.Decision.Reasons() {
			reasons = append(reasons, r.String())
		}
		stopped := ""
		if n := len(res.Trace); n > 0 {
			stopped = fmt.Sprintf("%d %v", res.Trace[n-1].Step, res.Trace[n-1].Result)
		}
		if res.FailedBecause != "" {
			stopped += " " + res.FailedBecause
		}
		if res.DecisionID == "" && d.Stopped != nil {
			d.Stopped(string(outcome), stopped, reasons, res.FailedError)
		}
		return RouteResult{Outcome: string(outcome), Reasons: reasons, StoppedAt: stopped}, nil
	}
	if res.DecisionID == "" || len(res.GrantIDs) != 1 || res.GrantIDs[0] == "" {
		return RouteResult{}, fmt.Errorf("%w: an ALLOW for the route step must carry a decision and exactly one grant", ErrBadAnswer)
	}
	return RouteResult{Outcome: string(outcome), DecisionID: res.DecisionID, GrantIDs: []string{res.GrantIDs[0]}}, nil
}

// disposition is the ESCALATE disposition the route step follows: the one given, or, when none is given and a Dispositions port is set, the one the Record holds for the
// correlation (A539: recovery re-reads the Record, never workflow history; INV-30). A correlation with no disposition (ErrNoDisposition), a read that fails and a reader that says
// "found" with no id are errors: Trust is not asked and no grant comes back. With no port an absent disposition stays absent.
func (d RouteDecider) disposition(ctx context.Context, r RouteRequest, given string) (string, error) {
	if given != "" || d.Dispositions == nil {
		return given, nil
	}
	id, err := d.Dispositions.DispositionFor(ctx, r.TenantID, r.CorrelationID)
	if err != nil {
		return "", fmt.Errorf("trustport: read the ESCALATE disposition of the correlation: %w", err)
	}
	if id == "" {
		return "", fmt.Errorf("%w: the disposition read found a decision with no ID", ErrBadAnswer)
	}
	return id, nil
}
