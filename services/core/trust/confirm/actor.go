package confirm

import (
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Actor kinds and confirmation (BEN-39 P8; A1490: "SELF is ineligible for an agent"; A1557; OD-P-232 open; REQ-TRU-009, INV-25, AGENT-16).
//
// An agent may be able to drive the session of the person it acts for, so a request an agent made is never confirmed under SELF: the requester's own answer would be the agent's. The
// checks below refuse that at the three points a confirmation passes: when the request is created, when an event resolves it, and when approval evidence is judged. For the same
// reason an agent's request never reaches a role confirmation (ROLE:approver; A1678, A1496): its only requirement form is MAKER_CHECKER, the approver channel. A pack rule may
// also require STEP_UP for an actor kind (A1557). No list is a default: with none, nothing is required, and the Founders decide whether a pack sets one (OD-P-232). A STEP_UP
// requirement is met only by STEP_UP evidence, which TRU-15's verifier alone gives; until it has a production caller the requirement cannot be met, and it fails closed: STEP_UP is
// not operational (A1678).

// The actor kinds of the contract (enums.v4 ActorKind; CON-09), taken from the generated type, never written by hand. An absent kind ("") means unspecified, as for every intent
// before Mode 2; it is never read as HUMAN or AGENT (OD-P-151): nothing here assigns a kind, it only lists and compares them.
const (
	ActorKindHuman   = string(contracts.EnumsV4ActorKindHUMAN)
	ActorKindService = string(contracts.EnumsV4ActorKindSERVICE)
	ActorKindAgent   = string(contracts.EnumsV4ActorKindAGENT)
)

// ActorKinds lists the contract's actor kinds in its order, for the test that compares them.
func ActorKinds() []string { return []string{ActorKindHuman, ActorKindService, ActorKindAgent} }

var (
	// ErrActorKind is a kind that is not one of the contract's. It is refused, never read as another kind.
	ErrActorKind = errors.New("confirm: the actor kind is not one of the contract's")
	// ErrSelfIneligibleForAgent refuses a SELF requirement on a request an agent made.
	ErrSelfIneligibleForAgent = errors.New("confirm: a SELF requirement cannot be met for a request an agent made")
	// ErrRoleIneligibleForAgent refuses a ROLE:<role> requirement (ROLE:approver or any other) on a request an agent made, and any other form that is not
	// MAKER_CHECKER: an agent's request never reaches a role confirmation, and its confirmation goes only to the approver channel (A1678, A1496).
	ErrRoleIneligibleForAgent = errors.New("confirm: only a MAKER_CHECKER requirement can be met for a request an agent made")
	// ErrAssuranceNotMet refuses a confirmation whose approval did not earn the assurance the pack requires.
	ErrAssuranceNotMet = errors.New("confirm: the approval did not earn the assurance the pack requires")
)

// knownKind is true for a contract actor kind. allowAbsent admits "" (a request with no kind).
func knownKind(kind string, allowAbsent bool) bool {
	switch kind {
	case ActorKindHuman, ActorKindService, ActorKindAgent:
		return true
	case "":
		return allowAbsent
	}
	return false
}

// agentRequirement refuses, for a request an agent made, every requirement form but MAKER_CHECKER, the approver channel (A1496, A1678): SELF is ErrSelfIneligibleForAgent and any
// other form (ROLE:approver, any ROLE:<role>, an unknown form) is ErrRoleIneligibleForAgent, because the person the agent acts for may answer it. Other kinds are
// left to the existing checks, unchanged.
func agentRequirement(requirement, requesterKind string) error {
	switch {
	case requesterKind != ActorKindAgent, requirement == requirementMaker:
		return nil
	case requirement == requirementSelf:
		return ErrSelfIneligibleForAgent
	}
	return ErrRoleIneligibleForAgent
}

// CheckRequirementFor refuses to create a request the requester's kind makes unsafe: for an agent, any requirement but MAKER_CHECKER (agentRequirement). Any other kind is left to
// the existing checks.
func CheckRequirementFor(requirement, requesterKind string) error {
	if !knownKind(requesterKind, true) {
		return ErrActorKind
	}
	return agentRequirement(requirement, requesterKind)
}

// ResolveFor is Resolve for a request whose requester's kind is known. An agent's request with any requirement but MAKER_CHECKER (SELF, any ROLE:<role>; A1678) is
// APPROVER_NOT_ELIGIBLE, in Resolve's place in the order (after the request and the expiry), whoever answers and whatever the reply. An unknown kind is an error and no resolution.
func ResolveFor(req Request, requesterKind string, ev Event, fresh BindingInput) (Resolution, error) {
	if !knownKind(requesterKind, true) {
		return "", ErrActorKind
	}
	res, err := Resolve(req, ev, fresh)
	if err != nil {
		return "", err
	}
	if agentRequirement(req.Requirement, requesterKind) != nil && res != WrongRequest && res != Expired {
		return NotEligible, nil // Resolve checks the request and the expiry before eligibility, and eligibility before the reply and the binding
	}
	return res, nil
}

// CheckEvidenceFor is CheckEvidence for a request whose requester's kind is known: the person's own evidence never answers a SELF request their agent made (ErrEvidenceSelf), and no
// evidence answers any other requirement but MAKER_CHECKER on an agent's request (ErrRoleIneligibleForAgent; A1678). The policy is still checked first, as CheckEvidence does.
func CheckEvidenceFor(pol EvidencePolicy, req Request, requesterKind string, requestedAt time.Time, exp Expected, ap VerifiedApproval, now time.Time) (string, error) {
	if !knownKind(requesterKind, true) {
		return "", ErrActorKind
	}
	if !pol.valid() {
		return "", ErrEvidencePolicy
	}
	if err := agentRequirement(req.Requirement, requesterKind); errors.Is(err, ErrSelfIneligibleForAgent) {
		return "", ErrEvidenceSelf
	} else if err != nil {
		return "", err
	}
	return CheckEvidence(pol, req, requestedAt, exp, ap, now)
}

// RequiredAssurance is the assurance the pack requires of a confirmation of a request made by requesterKind: STEP_UP when the pack's rule names that kind, and nothing otherwise
// (no rule, no requirement: A1557). stepUpKinds is the pack's list for the capability; a list or a kind that is not the contract's is an error, never a guess.
func RequiredAssurance(stepUpKinds []string, requesterKind string) (string, error) {
	if !knownKind(requesterKind, true) {
		return "", ErrActorKind
	}
	required := ""
	for _, k := range stepUpKinds {
		if !knownKind(k, false) {
			return "", fmt.Errorf("%w: the pack names %q", ErrActorKind, k)
		}
		if k == requesterKind {
			required = AssuranceStepUp
		}
	}
	return required, nil
}

// CheckAssurance fails closed: no requirement is met by anything; STEP_UP is met only by STEP_UP, compared exactly; any other requirement is never met.
//
// STEP_UP is NOT OPERATIONAL (A1678): no production evidence verifier earns STEP_UP today (TRU-15's verifier has no production caller), so a STEP_UP requirement cannot be met in
// production and refuses every confirmation it governs. It stays fail-closed; it must not be read as a working step-up.
func CheckAssurance(required, earned string) error {
	switch required {
	case "":
		return nil
	case AssuranceStepUp:
		if earned == AssuranceStepUp {
			return nil
		}
	}
	return ErrAssuranceNotMet
}
