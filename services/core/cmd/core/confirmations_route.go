package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// confirmations_route.go: POST /v1/confirmations/{confirmation_request_id} (PERD 39.2, REQ-TRU-009, INV-12, INV-25; A341, interim, relayed, not yet committed; task TRU-12). The approver's identity and role come from the verified session only (INV-12). The store owns CONFIRMATION_RECEIVED: its Answer records the answer and appends the event in one transaction, and if that fails nothing else happens (PERD 32.4). First answer wins. The route never issues a grant: an ACCEPT leads to a fresh evaluation (INV-25), which is another component's.

// ConfirmationAnswer is the body of the route: {request_id, response}.
type ConfirmationAnswer struct {
	RequestID string
	Response  confirm.Response
}

// ConfirmationAnswerDecoder turns the body into an answer. The default is confirmation-answer.v1's generated type.
type ConfirmationAnswerDecoder func(body []byte) (ConfirmationAnswer, error)

// ConfirmationRequests finds the request a path names, for this tenant only.
type ConfirmationRequests interface {
	Lookup(ctx context.Context, tenant, requestID string) (confirm.StoredRequest, bool, error)
}

// ConfirmationAnswerInput is an approver's answer with the identity the session gave (INV-12); At is Unix seconds from the core's clock. It mirrors the store's AnswerInput.
type ConfirmationAnswerInput struct {
	TenantID, RequestID, ApproverID, ApproverKind string
	Roles                                         []string
	Response                                      confirm.Response
	At                                            int64
	// ApprovalJTI and Assurance are set only for an ACCEPT that passed the approval-evidence gate (TRU-15): the token's once-only id, which the store keeps unique (A832), and the assurance
	// the evidence earned. Both are empty when no gate is composed and for a DECLINE.
	ApprovalJTI, Assurance string
	// Approval is how the approver authenticated, when and through which channel, for the Record (TRU-15); nil whenever ApprovalJTI is empty.
	Approval *confirm.ApprovalFacts
	// StandingLabel is the label of the synthetic standing source when it showed the approver in force (A1787); empty for a real source. The store records it in CONFIRMATION_RECEIVED.
	StandingLabel string
}

// ConfirmationRefusal is a refused answer attributable to a verified principal (A1789): every member is the session's or the path's, never the body's (INV-12).
type ConfirmationRefusal struct {
	TenantID, RequestID, PrincipalID, PrincipalKind string
	Outcome                                         string // not_eligible or standing
}

// ConfirmationRefusals records a refusal at most once for each principal and request (the store's rule), as an existing SECURITY_EVENT kind. It returns true only when it recorded.
type ConfirmationRefusals interface {
	NoteRefusal(ctx context.Context, r ConfirmationRefusal) (bool, error)
}

// RefusalMetrics counts refusals (a counter hook: the metrics package of the core is not on this base, so the name and the registration are for the composition that has one). Every refusal is counted,
// recorded or not; the outcome is an enum word of this file, never an identifier.
type RefusalMetrics interface {
	ConfirmationRefused(outcome string, recorded bool)
}

// StandingLabels says which label the answer carries for a tenant: the synthetic source's when it answers for the tenant, and "" otherwise.
type StandingLabels interface {
	LabelFor(ctx context.Context, tenantID string) (string, error)
}

// ApprovalTokenHeader is the request header that carries the approver's separate approval token on the human approval channel (A1774). No other route reads it, and the agent API never does.
const ApprovalTokenHeader = "X-Noema-Approval-Token" // #nosec G101 -- the name of an HTTP header, not its value

// ApprovalEvidence is the gate of TRU-15 (REQ-TRU-009, INV-12, INV-25, AGENT-16). Verify is the approval-token verifier of trust/approval; PolicyOf gives the approval_evidence policy of the
// pack that owns the capability in the tenant, the empty one when no single pack does. A policy has no default in code: one with any part missing refuses every approval (confirm.CheckEvidence). A
// route with no gate composed accepts no approver approval (A1810).
type ApprovalEvidence struct {
	Verify   func(token string) (confirm.VerifiedApproval, error)
	Policy   confirm.EvidencePolicy // the one policy of a gate with no PolicyOf; the composition always sets PolicyOf and leaves this empty
	PolicyOf func(tenant, capability string) confirm.EvidencePolicy
}

// policyFor is the policy an approval of the capability is judged by in the tenant.
func (e *ApprovalEvidence) policyFor(tenant, capability string) confirm.EvidencePolicy {
	if e.PolicyOf == nil {
		return e.Policy
	}
	return e.PolicyOf(tenant, capability)
}

// ErrApprovalReplayed: the approval token's once-only id was already used for another approval (A832). The store adapter maps its own unique violation to it.
var ErrApprovalReplayed = errors.New("cmd/core: the approval token was already used")

// ErrConfirmationAnswered: the request was answered before, differently or by another approver (first answer wins). The store adapter maps its own conflict to it.
var ErrConfirmationAnswered = errors.New("cmd/core: the confirmation request was answered before")

// ErrConfirmationExpired: the store's own clock found the request expired when the answer arrived (A607, A368 (iv)); nothing was recorded. The store adapter maps its own error to it.
var ErrConfirmationExpired = errors.New("cmd/core: the confirmation request has expired")

// ErrConfirmationSelfApproval: the store refused an answer by the request's own requester (TRU-23, REQ-TRU-017 (a)): the second line behind the route's own eligibility check. The store adapter maps its own error to it.
var ErrConfirmationSelfApproval = errors.New("cmd/core: the requester cannot answer their own request")

// ErrConfirmationPrincipalForm: the store refused a principal id outside the one principal id format (platform/principalid), a colon included: the Record's actor <kind>:<id> cannot carry it (A761; TRU-25, A1836; TRU-RELEASE-2). The store adapter maps its own error to it. The
// route refuses such a principal explicitly (403, its own log line, its own counted outcome); it is never reported as an outage and never dropped without a trace.
var ErrConfirmationPrincipalForm = errors.New("cmd/core: the principal id cannot be recorded as an actor")

// ConfirmationAnswers is the store's single method: it records the answer and appends CONFIRMATION_RECEIVED in one transaction, returns the event ID, and returns the stored event ID
// for the identical first answer again. A second, different answer is ErrConfirmationAnswered. Answer needs a context deadline.
type ConfirmationAnswers interface {
	Answer(ctx context.Context, a ConfirmationAnswerInput) (string, error)
}

// confirmationRouteConfig is everything the route needs; nothing has a default. Timeout bounds the store's calls.
type confirmationRouteConfig struct {
	Requests ConfirmationRequests
	Answers  ConfirmationAnswers
	Clock    clock.Clock
	Timeout  time.Duration
	Decode   ConfirmationAnswerDecoder
	Logger   *slog.Logger // optional: nil logs nothing
	// Continue is told, after the Record holds an ACCEPT, which request it was (the tenant is the session's). It starts the investigation's fresh evaluation and returns at once; it
	// is not asked for a DECLINE, an expiry or a refused answer. Optional: nil continues nothing (the answer is still recorded).
	Continue func(tenantID, requestID string)
	// Evidence is the approval-evidence gate (TRU-15). nil is the state with the settings unset: no approver approval is accepted (A1810); the end user's own confirmation is unaffected.
	Evidence *ApprovalEvidence
	// Standing is the approver's authority check (TRU-23, REQ-TRU-017 (b); TRU-24, A1787): an answer is recorded only if the source shows the approver's authority in force at the time of the
	// answer. Required: nil is a refusal of every answer, never a skip.
	Standing confirm.StandingSource
	// Refusals, Metrics and Labels are optional (TRU-24): nil records no refusal, counts none and labels no answer. An answer is never accepted or refused differently because they are absent.
	Refusals ConfirmationRefusals
	Metrics  RefusalMetrics
	Labels   StandingLabels
}

// Refusal outcomes and their fixed log text: one line per refused answer, carrying the outcome, tenant, request ID (from the path) and the session's principal ID only. Never the body, the answer or a role.
const (
	outcomeNotEligible      = "not_eligible"
	outcomeWrongRequest     = "wrong_request"
	outcomeExpired          = "expired"
	outcomeAlreadyAnswered  = "already_answered"
	outcomeEvidence         = "evidence"
	outcomeStanding         = "standing"
	outcomePrincipalForm    = "principal_form"
	msgRefusedNotEligible   = "confirmation answer refused: not eligible"
	msgRefusedWrongRequest  = "confirmation answer refused: wrong request"
	msgRefusedExpired       = "confirmation answer refused: expired"
	msgRefusedAlreadyAnswer = "confirmation answer refused: already answered"
	msgRefusedEvidence      = "confirmation answer refused: approval evidence"
	msgRefusedStanding      = "confirmation answer refused: approver authority"
	msgRefusedPrincipalForm = "confirmation answer refused: principal id form"
	msgNotRecordedForm      = "confirmation refusal could not be recorded: principal id form"
)

func (c confirmationRouteConfig) logRefusal(ctx context.Context, msg, outcome, tenant, requestID, principal string) {
	if c.Logger == nil {
		return
	}
	c.Logger.LogAttrs(ctx, slog.LevelWarn, msg, slog.String("outcome", outcome), slog.String("tenant", tenant), slog.String("request_id", requestID), slog.String("principal_id", principal))
}

// noted counts a refusal and, for one that is attributable to the session's principal, notes it with the session's own tenant, role and ID and the request of the path. A failed note changes nothing: the
// refusal stands and is logged without the cause.
func (c confirmationRouteConfig) noted(ctx context.Context, p session.Principal, requestID, outcome string, note bool) {
	recorded := false
	if note && c.Refusals != nil {
		ok, err := c.Refusals.NoteRefusal(ctx, ConfirmationRefusal{TenantID: p.Tenant, RequestID: requestID, PrincipalID: p.ID, PrincipalKind: string(p.Role), Outcome: outcome})
		recorded = err == nil && ok
		switch {
		case errors.Is(err, ErrConfirmationPrincipalForm): // the principal's id cannot be an actor: the refusal stands, is logged with its reason and counted as not recorded (TRU-25, A1836)
			c.logRefusal(ctx, msgNotRecordedForm, outcome, p.Tenant, requestID, p.ID)
		case err != nil:
			c.logRefusal(ctx, "confirmation refusal could not be recorded", outcome, p.Tenant, requestID, p.ID)
		}
	}
	if c.Metrics != nil {
		c.Metrics.ConfirmationRefused(outcome, recorded)
	}
}

// checkStanding is nil only when the source shows the approver's authority in force. With no source composed it refuses (A1787: fail closed, never a skip), so a route built without one answers no one.
func (c confirmationRouteConfig) checkStanding(ctx context.Context, tenant, approver string) error {
	return confirm.CheckStanding(ctx, c.Standing, tenant, approver)
}

var confirmationRequestPath = regexp.MustCompile(`\Acfr_[0-9A-Za-z]{2,32}\z`)

var errConfirmationAnswer = errors.New("cmd/core: the confirmation answer is not valid")

// decodeConfirmationAnswer decodes confirmation-answer.v1 through its generated type (closed object, both members required, the response enum) and adds the request ID's form and
// one document only (INV-12: no member the contract lacks reaches the handler).
func decodeConfirmationAnswer(body []byte) (ConfirmationAnswer, error) {
	var in contracts.ConfirmationAnswerV1
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&in); err != nil {
		return ConfirmationAnswer{}, errConfirmationAnswer
	}
	if _, err := dec.Token(); err != io.EOF {
		return ConfirmationAnswer{}, errConfirmationAnswer
	}
	id := string(in.RequestId)
	if !confirmationRequestPath.MatchString(id) {
		return ConfirmationAnswer{}, errConfirmationAnswer
	}
	switch r := confirm.Response(in.Response); r {
	case confirm.Accept, confirm.Decline:
		return ConfirmationAnswer{RequestID: id, Response: r}, nil
	}
	return ConfirmationAnswer{}, errConfirmationAnswer
}

// confirmationRoute is the route. Roles: approver and end user (an end user answers only a SELF request, below); ops and audit never reach the handler.
func confirmationRoute(c confirmationRouteConfig) edge.Route {
	decode := c.Decode
	if decode == nil {
		decode = decodeConfirmationAnswer
	}
	return edge.Route{Pattern: "POST /v1/confirmations/{confirmation_request_id}", Roles: rolesConfirmers, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		corr := session.CorrelationFromContext(r.Context())
		p, ok := session.FromContext(r.Context())
		if !ok {
			publicError(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "The request cannot be served.", corr)
			return
		}
		pathID := r.PathValue("confirmation_request_id")
		if !confirmationRequestPath.MatchString(pathID) {
			publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			publicError(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "The request is not acceptable.", corr)
			return
		}
		ans, err := decode(raw)
		if err != nil {
			publicError(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "The request is not acceptable.", corr)
			return
		}
		kinds, hasKinds := c.Requests.(requesterKinds) // A1678: the requester's kind is the stored intent's; a store that cannot say it answers nothing
		if c.Requests == nil || !hasKinds || c.Answers == nil || c.Clock == nil || c.Timeout <= 0 {
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
			return
		}
		if ans.RequestID != pathID {
			c.logRefusal(r.Context(), msgRefusedWrongRequest, outcomeWrongRequest, p.Tenant, pathID, p.ID)
			publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), c.Timeout) // the earlier of the request's deadline and the configured bound
		defer cancel()
		stored, found, err := c.Requests.Lookup(ctx, p.Tenant, pathID)
		req := stored.Request
		if err != nil {
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
			return
		}
		if !found {
			publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
			return
		}
		// A607, A612: the request's expiry is the DATABASE's verdict, read with the request; a request at or past its expiry by the database's clock is expired. The application clock decides nothing
		// about expiry and is never rounded up against it.
		if stored.Expired {
			c.logRefusal(ctx, msgRefusedExpired, outcomeExpired, p.Tenant, pathID, p.ID)
			publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeCONFIRMATIONEXPIRED, "This confirmation has expired.", corr)
			return
		}
		kind, err := kinds.RequesterKind(ctx, p.Tenant, pathID)
		if err != nil {
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
			return
		}
		at := c.Clock.Now().Unix()
		// The binding is compared by the fresh evaluation, not here: the request's own binding stands in so only the reply, the approver and the time are judged. Identity and roles are the session's.
		// ResolveFor (A1678): an agent's request under SELF or any ROLE requirement is APPROVER_NOT_ELIGIBLE whoever answers; a person's request (no kind) resolves as Resolve does.
		res, err := confirm.ResolveFor(req, kind, confirm.Event{RequestID: ans.RequestID, ApproverID: p.ID, ApproverRoles: []string{string(p.Role)}, Response: ans.Response, At: req.ExpiresAt}, req.Binding) // At: expiry was judged by the database above, so the event is never
		if err == nil && p.Role != session.RoleApprover && req.Requirement != confirm.RequirementSelf {
			res = confirm.NotEligible // an end-user session answers only a request that asks for the requester themselves
		}
		switch {
		case err != nil:
			publicError(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "The request cannot be served.", corr)
			return
		case res == confirm.NotEligible:
			c.logRefusal(ctx, msgRefusedNotEligible, outcomeNotEligible, p.Tenant, pathID, p.ID)
			c.noted(ctx, p, pathID, outcomeNotEligible, true)
			publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
			return
		case res == confirm.WrongRequest:
			c.logRefusal(ctx, msgRefusedWrongRequest, outcomeWrongRequest, p.Tenant, pathID, p.ID)
			publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
			return
		case res == confirm.Expired:
			c.logRefusal(ctx, msgRefusedExpired, outcomeExpired, p.Tenant, pathID, p.ID)
			publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeCONFIRMATIONEXPIRED, "This confirmation has expired.", corr)
			return
		case res != confirm.Proceed && res != confirm.Declined:
			publicError(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "The request cannot be served.", corr)
			return
		}
		in := ConfirmationAnswerInput{TenantID: p.Tenant, RequestID: pathID, ApproverID: p.ID, ApproverKind: string(p.Role), Roles: []string{string(p.Role)}, Response: ans.Response, At: at}
		if ans.Response == confirm.Accept && req.Requirement != confirm.RequirementSelf {
			// TRU-15, A1810: an ACCEPT of a request that needs an approver is judged by the approver's separate token, whether or not a gate was composed. With no gate composed no approver approval is
			// accepted (the check is never skipped). The end user's own confirmation (requirement SELF) keeps its own path with no approver token. Only a token that Trust itself verified, judged
			// against the pack's policy, earns the ACCEPT. The cause is never sent or logged: one refusal for every failure (A828.2).
			ap, verr := c.Evidence.verified(r.Header.Get(ApprovalTokenHeader))
			if verr == nil {
				_, verr = confirm.CheckEvidence(c.Evidence.policyFor(p.Tenant, req.Binding.CapabilityID), req, stored.RequestedAt, confirm.Expected{TenantID: p.Tenant, ApproverID: p.ID, DecisionID: stored.DecisionID, PacketHash: req.Binding.PacketHash}, ap, c.Clock.Now())
			}
			if verr != nil {
				c.logRefusal(ctx, msgRefusedEvidence, outcomeEvidence, p.Tenant, pathID, p.ID)
				publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
				return
			}
			in.ApprovalJTI, in.Assurance = ap.JTI, confirm.AssuranceStepUp
			in.Approval = &confirm.ApprovalFacts{Method: ap.AMR, AuthenticatedAt: ap.AuthTime, Channel: c.Evidence.policyFor(p.Tenant, req.Binding.CapabilityID).Channel, BindingHash: ap.BindingHash}
		}
		// TRU-23 (REQ-TRU-017 (b)): the approver's authority is shown in force now, at the time of the answer, in case it was revoked while the request waited. It is asked after eligibility and the
		// evidence, so a caller who may not answer causes no lookup, and before the store, so nothing is recorded for a revoked approver. An answer is judged here every time it arrives, a replay
		// included. The cause is never sent or logged: one refusal for a revoked or unknown approver, and an unavailable source is 503.
		if serr := c.checkStanding(ctx, p.Tenant, p.ID); serr != nil {
			if errors.Is(serr, confirm.ErrStandingUnavailable) {
				publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
				return
			}
			c.logRefusal(ctx, msgRefusedStanding, outcomeStanding, p.Tenant, pathID, p.ID)
			c.noted(ctx, p, pathID, outcomeStanding, true)
			publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
			return
		}
		if c.Labels != nil { // A1787: an answer shown in force by the synthetic source says so in the Record; a label that cannot be read is an unavailable service, never an unlabelled answer
			label, lerr := c.Labels.LabelFor(ctx, p.Tenant)
			if lerr != nil {
				publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
				return
			}
			in.StandingLabel = label
		}
		// The store records the answer and appends CONFIRMATION_RECEIVED in one transaction (PERD 32.4: the Record first); the route appends nothing itself. First answer wins.
		_, err = c.Answers.Answer(ctx, in)
		switch {
		case errors.Is(err, ErrConfirmationSelfApproval): // the store's second line (TRU-23): the requester answers nothing but a SELF request
			c.logRefusal(ctx, msgRefusedNotEligible, outcomeNotEligible, p.Tenant, pathID, p.ID)
			c.noted(ctx, p, pathID, outcomeNotEligible, true)
			publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
			return
		case errors.Is(err, ErrConfirmationPrincipalForm): // the principal's id holds a colon: no actor can carry it, so the route refuses it explicitly, counts it, and records nothing (TRU-25, A1836)
			c.logRefusal(ctx, msgRefusedPrincipalForm, outcomePrincipalForm, p.Tenant, pathID, p.ID)
			c.noted(ctx, p, pathID, outcomePrincipalForm, false)
			publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
			return
		case errors.Is(err, ErrApprovalReplayed):
			c.logRefusal(ctx, msgRefusedEvidence, outcomeEvidence, p.Tenant, pathID, p.ID)
			publicError(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeAPPROVERNOTELIGIBLE, "This reply cannot be accepted.", corr)
			return
		case errors.Is(err, ErrConfirmationExpired): // the request expired between the read and the store (A368 (iv)); nothing was recorded
			c.logRefusal(ctx, msgRefusedExpired, outcomeExpired, p.Tenant, pathID, p.ID)
			publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeCONFIRMATIONEXPIRED, "This confirmation has expired.", corr)
			return
		case errors.Is(err, ErrConfirmationAnswered):
			c.logRefusal(ctx, msgRefusedAlreadyAnswer, outcomeAlreadyAnswered, p.Tenant, pathID, p.ID)
			publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeIDEMPOTENCYCONFLICT, "This request has already been answered.", corr)
			return
		case err != nil:
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
			return
		}
		if ans.Response == confirm.Accept && c.Continue != nil {
			c.Continue(p.Tenant, pathID) // the Record holds the answer: a continuation that cannot run is the continuation's to report, the answer stands
		}
		out, err := crypto.CanonicalJSON(map[string]any{"schema_version": "1.0", "state": "received"})
		if err != nil {
			publicError(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "The request cannot be served.", corr)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(out)
	})}
}

var rolesConfirmers = []session.Role{session.RoleApprover, session.RoleEndUser}

// verified reads a token the gate's verifier accepts. No gate (nil), a missing token, a missing verifier and a refusal are all the same failure.
func (e *ApprovalEvidence) verified(token string) (confirm.VerifiedApproval, error) {
	if e == nil || token == "" || e.Verify == nil {
		return confirm.VerifiedApproval{}, errors.New("cmd/core: no approval token")
	}
	return e.Verify(token)
}
