package confirm

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Approval evidence (TRU-15, N2; OD-P-150, A828.4; REQ-TRU-009, INV-25, INV-12, AGENT-16).
//
// The channel an agent cannot drive is a separate approval token with its own audience. Trust verifies that token itself (signature, expiry, audience) and hands only what it verified to CheckEvidence,
// which never reads a request body, a route or a header. The pack's policy says how fresh a login must be and which factors count; it has no default here, so a policy with any part missing refuses
// every approval. An evidence failure is NOT_AUTHORIZED (A828.2): every cause below wraps ErrEvidence.

// Assurance values this check can return. They are the contract's words (`enums.v1` Assurance); a test compares them.
const (
	AssuranceStepUp = "STEP_UP"
)

// EvidencePolicy is the pack's rule for a STRONG approval. All three parts are pack data set by the Founders (AGENT-16).
type EvidencePolicy struct {
	MaxAge        time.Duration // the longest time between the login and the ACCEPT; a login exactly this old is allowed
	AllowedAMR    []string      // every factor the token names must be listed: it must exclude any factor an agent can complete in the person's open browser
	PossessionAMR []string      // at least one factor the token names must be listed: a possession factor on a separate channel (a subset of AllowedAMR)
	Channel       string        // the declared id of the approval channel; CheckEvidence does not judge it, the Record keeps it with the approval
}

// VerifiedApproval is what Trust read from a token it verified. Nothing else may build one.
type VerifiedApproval struct {
	BindingHash string    // the confirmation request's binding hash, carried as a claim: a token for another action carries another one
	TenantID    string    // the tenant the token was issued in
	SubjectID   string    // the person the token was issued to: the only source of who approved
	DecisionID  string    // the decision the approval is for, carried as a claim
	PacketHash  string    // the hash of the approval packet the approver was shown, carried as a claim
	AuthTime    time.Time // when the approver logged in
	AMR         []string  // the factors the login used
	JTI         string    // the token's once-only id (the unique column of A832 enforces the single use)
}

// Expected is what the caller knows without the token: the approver's tenant and identity from the authenticated session (INV-12: never the token's, never a body's), and the decision and the
// packet hash from the stored request. The token must say the same, member for member, or the approval is refused.
type Expected struct {
	TenantID   string
	ApproverID string
	DecisionID string
	PacketHash string
}

// The causes. Every one wraps ErrEvidence.
// jtiForm is the form of a once-only id the column accepts (migration 0075).
var jtiForm = regexp.MustCompile(`^[A-Za-z0-9_.:@-]{1,128}$`)

var (
	ErrEvidence              = errors.New("confirm: the approval evidence is not authorised")
	ErrEvidencePolicy        = fmt.Errorf("%w: the pack's evidence policy is missing a part", ErrEvidence)
	ErrEvidenceBinding       = fmt.Errorf("%w: the token is not for this request's action", ErrEvidence)
	ErrEvidenceSubject       = fmt.Errorf("%w: the token is not the approver's own", ErrEvidence)
	ErrEvidenceSelf          = fmt.Errorf("%w: the requester cannot approve their own request", ErrEvidence)
	ErrEvidenceDecision      = fmt.Errorf("%w: the token is not for this decision", ErrEvidence)
	ErrEvidencePacket        = fmt.Errorf("%w: the token is not for the packet the approver was shown", ErrEvidence)
	ErrEvidenceBeforeRequest = fmt.Errorf("%w: the login is not after the request", ErrEvidence)
	ErrEvidenceStale         = fmt.Errorf("%w: the login is older than the pack allows or in the future", ErrEvidence)
	ErrEvidenceFactor        = fmt.Errorf("%w: the login's factors are not the pack's", ErrEvidence)
	ErrEvidenceJTI           = fmt.Errorf("%w: the token has no once-only id", ErrEvidence)
)

// valid reports whether every part of the policy is present and consistent. A missing part is never filled in.
func (p EvidencePolicy) valid() bool {
	if p.MaxAge <= 0 || len(p.AllowedAMR) == 0 || len(p.PossessionAMR) == 0 {
		return false
	}
	allowed := make(map[string]bool, len(p.AllowedAMR))
	for _, f := range p.AllowedAMR {
		if f == "" {
			return false
		}
		allowed[f] = true
	}
	for _, f := range p.PossessionAMR {
		if !allowed[f] {
			return false
		}
	}
	return true
}

// CheckEvidence judges an approval against its request and the pack's policy. requestedAt is when the request was created and now is the ACCEPT's time; the caller passes both (this package never
// reads the clock). exp is what the session and the stored request say (see Expected). It returns the assurance the approval earned, or the first cause it fails on, in this order: the policy,
// the binding, the approver (the token's tenant and subject are the session's), self-approval, the decision, the packet, the token id, the login's time, its age, its factors.
//
// Self-approval (INV-25): unless the request's requirement is SELF, the approver must not be the requester or a principal behind them, and a request whose requester was not recorded cannot show that they are not. A SELF
// requirement (a customer confirming their own act) takes the requester alone.
func CheckEvidence(pol EvidencePolicy, req Request, requestedAt time.Time, exp Expected, ap VerifiedApproval, now time.Time) (string, error) {
	if !pol.valid() {
		return "", ErrEvidencePolicy
	}
	want, err := BindingHash(req.Binding)
	if err != nil || ap.BindingHash == "" || ap.BindingHash != want {
		return "", ErrEvidenceBinding
	}
	if exp.TenantID == "" || exp.ApproverID == "" || ap.TenantID != exp.TenantID || ap.SubjectID != exp.ApproverID {
		return "", ErrEvidenceSubject
	}
	if req.Requirement == RequirementSelf {
		if exp.ApproverID != req.RequesterID {
			return "", ErrEvidenceSubject
		}
	} else if !mayApprove(req, exp.ApproverID) {
		return "", ErrEvidenceSelf
	}
	if exp.DecisionID == "" || ap.DecisionID != exp.DecisionID {
		return "", ErrEvidenceDecision
	}
	if exp.PacketHash == "" || ap.PacketHash != exp.PacketHash {
		return "", ErrEvidencePacket
	}
	if !jtiForm.MatchString(ap.JTI) { // the same character set and length as the column confirmation_answer.approval_jti, so a token that verifies can always be stored
		return "", ErrEvidenceJTI
	}
	if ap.AuthTime.IsZero() || !ap.AuthTime.After(requestedAt) {
		return "", ErrEvidenceBeforeRequest
	}
	if ap.AuthTime.After(now) || now.Sub(ap.AuthTime) > pol.MaxAge {
		return "", ErrEvidenceStale
	}
	if !factorsAllowed(pol, ap.AMR) {
		return "", ErrEvidenceFactor
	}
	return AssuranceStepUp, nil
}

// factorsAllowed is true when the token names at least one factor and every one is allowed, and at least one is a possession factor. Comparison is exact: no case folding, no trimming.
func factorsAllowed(pol EvidencePolicy, amr []string) bool {
	if len(amr) == 0 {
		return false
	}
	possession := false
	for _, f := range amr {
		if !contains(pol.AllowedAMR, f) {
			return false
		}
		if contains(pol.PossessionAMR, f) {
			possession = true
		}
	}
	return possession
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
