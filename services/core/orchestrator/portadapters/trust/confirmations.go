package trustport

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// Errors of the confirmation path. Callers compare with errors.Is.
var (
	// ErrApproverNotEligible: the approver may not answer this request (confirm.NotEligible). The intake turns it into UNKNOWN.
	ErrApproverNotEligible = errors.New("trustport: the approver is not eligible for this confirmation request")
	// ErrWrongRequest: the answer names another request, or is neither ACCEPT nor DECLINE (confirm.WrongRequest). Fail closed.
	ErrWrongRequest = errors.New("trustport: the answer does not belong to this confirmation request")
)

// ConfirmationTerms is what the pack's policy says about one request.
type ConfirmationTerms struct {
	Required    bool
	Requirement string // SELF, MAKER_CHECKER or ROLE:<role>
	ExpiresIn   time.Duration
	// StepUpKinds are the actor kinds whose requests the pack's rule requires STEP_UP assurance to confirm (assurance-requirement.v1; A1557; BEN-39 P8). Empty: none (no default).
	StepUpKinds []string
	// Packet is the pack's texts for the approval packet of the capability (A1337); nil for a capability the pack governs no write of, whose request has no packet.
	Packet *intake.PacketTerms
}

// ConfirmationPolicy reads the terms from the pack's policy.
type ConfirmationPolicy interface {
	Terms(ctx context.Context, a intake.AdmittedIntent) (ConfirmationTerms, error)
}

// GovernedConfirmationPolicy is the optional second question of a policy (A1337): the terms of the confirmation of a governed write that the governed gate found above the pack's approval
// threshold, when no policy rule asked for one. Required false (or no such policy) means the pack gives no terms, and the evaluation ends in an error: a write that needs a person is never
// allowed because the pack says nothing about who that person is.
type GovernedConfirmationPolicy interface {
	GovernedTerms(ctx context.Context, a intake.AdmittedIntent) (ConfirmationTerms, error)
}

// StoredAnswer is the approver's answer to a request, as the store holds it.
type StoredAnswer struct {
	EventID string // cfe_...
	Event   confirm.Event
}

// StoredRequest is a request with its answer, if any.
type StoredRequest struct {
	Request confirm.Request
	Answer  *StoredAnswer
	// Signed is true only when the store verified Trust's signature over the request's body, rebuilt from the stored row (A2276). The path never reads a signature: a request that is not Signed gives no grant.
	Signed bool
}

// ConfirmationStore is the read side of the confirmation store. The adapter never writes: the Recorder persists a new request and the immutable resolution row.
type ConfirmationStore interface {
	// Latest is the newest request of the intent of the principal, with its answer.
	Latest(ctx context.Context, tenantID, principalID, intentID string, version int) (StoredRequest, bool, error)
}

// ConfirmationDeps are the ports of the path.
type ConfirmationDeps struct {
	Policy ConfirmationPolicy
	Store  ConfirmationStore
	// Planner is asked for the plan hash (A369); the adapter never takes one from a stored or supplied value.
	Planner intake.Planner
	Clock   clock.Clock
	// Standing is the authority check of TRU-23 (REQ-TRU-017 (d), INV-17): a given confirmation becomes a grant's ground only if the source shows the approver and the initiating
	// principal in force now. Required (A1787): nil is a refusal of every approval, never a skip.
	Standing confirm.StandingSource
}

// ConfirmationPath implements intake.Confirmations over trust/confirm. Status is pure.
type ConfirmationPath struct{ d ConfirmationDeps }

var _ intake.Confirmations = ConfirmationPath{}

// NewConfirmationPath builds the adapter. A missing port is ErrConfig.
func NewConfirmationPath(d ConfirmationDeps) (ConfirmationPath, error) {
	if d.Policy == nil || d.Store == nil || d.Planner == nil || d.Clock == nil {
		return ConfirmationPath{}, ErrConfig
	}
	return ConfirmationPath{d: d}, nil
}

func validRequirement(r string) bool {
	switch {
	case r == confirm.RequirementSelf, r == "MAKER_CHECKER":
		return true
	case strings.HasPrefix(r, "ROLE:"):
		return len(r) > len("ROLE:")
	}
	return false
}

// ServesPolicyConfirm says the path records a policy CONFIRM at T13 and creates its request (A1565), so T11 lets the evaluation go on instead of returning the CONFIRM unrecorded.
func (ConfirmationPath) ServesPolicyConfirm() bool { return true }

// Status answers T13 and writes nothing: no request, no resolution row, no event. A Pending answer with a NewRequest tells the Recorder to persist a request; a Given answer
// tells whoever spends the confirmation to insert the immutable resolution row (trust/recorder.RecordConfirmation). Tenant, principal and intent are the admitted intent's
// (INV-12). Given only for confirm.Proceed against the binding rebuilt from the stored request's six values and f (INV-25); every doubt is Pending, Declined or an error.
func (c ConfirmationPath) Status(ctx context.Context, a intake.AdmittedIntent, f intake.FreshBinding) (intake.Confirmation, error) {
	d := c.d
	if d.Policy == nil || d.Store == nil || d.Planner == nil || d.Clock == nil {
		return intake.Confirmation{}, ErrConfig
	}
	if a.TenantID == "" || a.PrincipalID == "" || a.IntentID == "" {
		return intake.Confirmation{}, ErrSession
	}
	terms, err := d.Policy.Terms(ctx, a)
	if err != nil {
		return intake.Confirmation{}, fmt.Errorf("trustport: read the confirmation policy: %w", err)
	}
	if f.ConfirmRequired {
		gp, ok := d.Policy.(GovernedConfirmationPolicy)
		if !ok {
			return intake.Confirmation{}, fmt.Errorf("%w: the policy gives no terms for a governed approval", ErrBadAnswer)
		}
		if terms, err = gp.GovernedTerms(ctx, a); err != nil {
			return intake.Confirmation{}, fmt.Errorf("trustport: read the governed confirmation terms: %w", err)
		}
		if !terms.Required {
			return intake.Confirmation{}, fmt.Errorf("%w: the pack gives no terms for a governed approval", ErrBadAnswer)
		}
	}
	if terms.Required && f.NoPolicyConfirm && !f.ConfirmRequired { // A1565: T11 found no CONFIRM rule that applies to this intent, so the capability's terms are not asked for
		terms.Required = false
	}
	if !terms.Required {
		return intake.Confirmation{Status: intake.ConfirmationNotRequired}, nil
	}
	if !validRequirement(terms.Requirement) || terms.ExpiresIn <= 0 {
		return intake.Confirmation{}, fmt.Errorf("%w: the policy names an unusable approver requirement or expiry", ErrBadAnswer)
	}
	if err := stepUpMet(terms.StepUpKinds, a); err != nil {
		return intake.Confirmation{}, err
	}
	planHash, err := c.planHash(ctx, a, f.OriginalMagnitude, f.SealedFacts, f.PolicyParams, f.Capabilities)
	if err != nil {
		return intake.Confirmation{}, err
	}
	fresh := intake.Confirmation{Status: intake.ConfirmationPending, NewRequest: &intake.RequestSpec{Requirement: terms.Requirement, TTL: terms.ExpiresIn, Packet: terms.Packet}}
	stored, found, err := d.Store.Latest(ctx, a.TenantID, a.PrincipalID, a.IntentID, a.Version)
	if err != nil {
		return intake.Confirmation{}, fmt.Errorf("trustport: read the confirmation store: %w", err)
	}
	if !found {
		return fresh, nil
	}
	req := stored.Request
	b := req.Binding
	if !ownRequest(req, a) {
		return fresh, nil
	}
	expired := d.Clock.Now().Unix() > req.ExpiresAt
	if stored.Answer == nil {
		if expired || b.PlanHash != planHash || (f.ConfirmationBindingEvidenceHash != "" && b.EvidenceSetHash != f.ConfirmationBindingEvidenceHash) || (f.PolicyVersion != "" && b.PolicyVersion != f.PolicyVersion) {
			return fresh, nil
		}
		return intake.Confirmation{Status: intake.ConfirmationPending, RequestID: req.ID}, nil
	}
	b.EvidenceSetHash, b.PolicyVersion, b.PlanHash = f.ConfirmationBindingEvidenceHash, f.PolicyVersion, planHash
	res, err := confirm.ResolveFor(req, requesterKind(a), stored.Answer.Event, b) // A1678: an agent's SELF or ROLE request never proceeds; a person's resolves as Resolve does
	if err != nil {
		return intake.Confirmation{}, fmt.Errorf("%w: resolve the confirmation: %v", ErrBadAnswer, err)
	}
	switch res {
	case confirm.Proceed:
		if expired {
			return fresh, nil
		}
		if stored.Answer.EventID == "" {
			return intake.Confirmation{}, fmt.Errorf("%w: an answer with no event ID", ErrBadAnswer)
		}
		if !stored.Signed { // A2276: the grant path checks the request's signature again; the refusal is the binding mismatch of A897 (no reason), recorded with the REJECT
			return intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: req.ID}, nil
		}
		if refused, err := c.standing(ctx, a.TenantID, req, stored.Answer.Event.ApproverID); err != nil || refused {
			if err != nil {
				return intake.Confirmation{}, err
			}
			return intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: req.ID, RefusalReason: confirm.RefusalApproverNotEligible}, nil // TRU-23: no grant on an approval whose authority is not in force
		}
		return intake.Confirmation{Status: intake.ConfirmationGiven, EventID: stored.Answer.EventID, PlanHash: planHash, RequestID: req.ID}, nil
	case confirm.Declined:
		return intake.Confirmation{Status: intake.ConfirmationDeclined, RequestID: req.ID}, nil
	case confirm.BindingChanged:
		return intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: req.ID}, nil // A897: an ACCEPT given for another binding is refused, never turned into a new request
	case confirm.Expired, confirm.PolicyChanged:
		return fresh, nil
	case confirm.NotEligible:
		return intake.Confirmation{}, ErrApproverNotEligible
	case confirm.WrongRequest:
		return intake.Confirmation{}, ErrWrongRequest
	}
	return intake.Confirmation{}, fmt.Errorf("%w: resolution %q", ErrBadAnswer, res)
}

// LateAccept says whether the person's ACCEPT of this very intent was given for other evidence than the evidence read now, and names the request it answered (US-18; REQ-TRU-009, INV-25, A897). It is for a
// target a confirmed compensation has frozen, where no plan and no policy is asked for any more, so only the evidence value of the binding is compared, by the same rule as Status (confirm.Resolve). It
// writes nothing. No request, no answer, a decline, an answer out of time or not of an eligible person, and evidence with no digest, are not a late ACCEPT.
func (c ConfirmationPath) LateAccept(ctx context.Context, a intake.AdmittedIntent, evidenceHash string) (intake.Confirmation, bool, error) {
	if c.d.Store == nil {
		return intake.Confirmation{}, false, ErrConfig
	}
	if a.TenantID == "" || a.PrincipalID == "" || a.IntentID == "" {
		return intake.Confirmation{}, false, ErrSession
	}
	stored, found, err := c.d.Store.Latest(ctx, a.TenantID, a.PrincipalID, a.IntentID, a.Version)
	if err != nil {
		return intake.Confirmation{}, false, fmt.Errorf("trustport: read the confirmation store: %w", err)
	}
	if req := stored.Request; !found || stored.Answer == nil || evidenceHash == "" || !ownRequest(req, a) {
		return intake.Confirmation{}, false, nil
	}
	now := stored.Request.Binding
	now.EvidenceSetHash = evidenceHash
	res, err := confirm.Resolve(stored.Request, stored.Answer.Event, now)
	if err != nil {
		return intake.Confirmation{}, false, fmt.Errorf("%w: resolve the confirmation: %v", ErrBadAnswer, err)
	}
	if res != confirm.BindingChanged {
		return intake.Confirmation{}, false, nil
	}
	return intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: stored.Request.ID}, true, nil
}

// ownRequest says that the stored request is this principal's, for this very intent (INV-12).
func ownRequest(req confirm.Request, a intake.AdmittedIntent) bool {
	return req.ID != "" && req.Binding.PrincipalID == a.PrincipalID && req.RequesterID == a.PrincipalID && req.Binding.IntentHash == a.IntentHash
}

// NewConfirmationRequest is what the Recorder persists, in one transaction with the CONFIRM Decision Record, when Status answers Pending with a NewRequest: a new
// confirmation request (and its CONFIRMATION_REQUESTED event) that supersedes the intent's latest request, if any. The adapter hands over these values and persists nothing.
// The six binding values the request is bound to (capability, target, params, plan, and the evidence-set hash and policy version of the evaluation) are the Recorder's to supply.
type NewConfirmationRequest struct {
	TenantID      string
	CorrelationID string
	IntentID      string
	IntentVersion int
	IntentHash    string
	RequesterID   string // the admitted intent's PrincipalID (INV-12)
	Requirement   string // SELF, MAKER_CHECKER or ROLE:<role>
	TTL           time.Duration
	PlanHash      string // the plan hash the Planner gives now (A369)
}

// planHash asks the Planner for the plan of the admitted intent now (A369), built from the intent exactly as T14 builds its request: a confirmation is for one write. A refusal
// stays recognisable as intake.ErrPlanInvalid; an empty hash is never usable.
func (c ConfirmationPath) planHash(ctx context.Context, a intake.AdmittedIntent, m *intake.PlanMagnitude, sealed *intake.FactSet, params *intake.ParamSet, caps *intake.CapabilitySet) (string, error) {
	req := intake.PlanRequest{TenantID: a.TenantID, CorrelationID: a.CorrelationID, IntentID: a.IntentID, IntentVersion: a.Version, IntentHash: a.IntentHash,
		IntentNode: a.IntentNode, WriteRequired: true, Facts: intake.WithSealedFacts(intake.WithOriginalMagnitude(intake.WithIntentFacts(nil, a), m), sealedFactsOf(sealed))}
	if params != nil {
		req.PolicyParams = params.ByCapability
	}
	if caps != nil {
		req.Capabilities = append([]string(nil), caps.IDs...)
	}
	p, err := c.d.Planner.Plan(ctx, req)
	if err != nil {
		return "", fmt.Errorf("trustport: ask the planner for the plan hash: %w", err)
	}
	if p.Hash == "" {
		return "", fmt.Errorf("%w: the planner gave no plan hash", ErrBadAnswer)
	}
	return p.Hash, nil
}

// NewRequestFor builds the hand-over from the admitted intent and the spec Status returned, with the plan hash the Planner gives now (A369).
func (c ConfirmationPath) NewRequestFor(ctx context.Context, a intake.AdmittedIntent, s *intake.RequestSpec) (NewConfirmationRequest, error) {
	if c.d.Planner == nil {
		return NewConfirmationRequest{}, ErrConfig
	}
	h, err := c.planHash(ctx, a, nil, nil, nil, nil)
	if err != nil {
		return NewConfirmationRequest{}, err
	}
	return NewConfirmationRequest{TenantID: a.TenantID, CorrelationID: a.CorrelationID, IntentID: a.IntentID, IntentVersion: a.Version, IntentHash: a.IntentHash,
		RequesterID: a.PrincipalID, Requirement: s.Requirement, TTL: s.TTL, PlanHash: h}, nil
}

// stepUpMet refuses a confirmation whose requester's kind the pack's rule requires STEP_UP of (A1557; BEN-39 P8). Nothing in production earns STEP_UP yet: TRU-15's evidence check has
// no caller, so the assurance a confirmation can earn is none, and CheckAssurance fails closed. The refusal comes before any request is asked for or any answer is read, so no
// confirmation it governs is ever given. A person's intent has no kind (it is never read as HUMAN); an agent's is AGENT. A list outside the contract is an error, never a guess.
func stepUpMet(kinds []string, a intake.AdmittedIntent) error {
	required, err := confirm.RequiredAssurance(kinds, requesterKind(a))
	if err != nil {
		return err
	}
	return confirm.CheckAssurance(required, "")
}

// requesterKind is the actor kind of the admitted intent's requester: AGENT for an agent's proposal, and none for a person's intent (never read as HUMAN).
func requesterKind(a intake.AdmittedIntent) string {
	if a.Agent != nil {
		return confirm.ActorKindAgent
	}
	return ""
}

// sealedFactsOf is the facts of a FactSet; nil for none.
func sealedFactsOf(s *intake.FactSet) map[string]string {
	if s == nil {
		return nil
	}
	return s.Facts
}
