// Package confirm holds the confirmation contract (REQ-TRU-009, SoT §43.2a, INV-25): a CONFIRM decision creates a
// request bound by a hash to one exact action, and an approver's reply can lead to a fresh evaluation, never straight to a
// grant. An acceptance whose fresh binding differs from the request's produces a new decision, never a grant.
//
// Implements REQ-TRU-009.
//
// May import: the standard library.
//
// Must never: issue a grant, read the clock (the caller passes the event time), hold an expiry or a pack role name (the one platform role, ApproverRole, is the exception), or trust
// a principal that did not come from authentication.
package confirm

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
)

// BindingInput is the eight values a confirmation binds (SoT §43.2a), and the packet's hash when a packet exists (GW1, A1320). Every value is an identifier or a hash, so the
// canonical form needs no string escaping.
type BindingInput struct {
	PrincipalID     string
	IntentHash      string
	CapabilityID    string
	TargetRef       string
	ParamsHash      string
	EvidenceSetHash string
	PlanHash        string
	PolicyVersion   string
	// PacketHash is the hash of the approval packet of a governed write above the pack's threshold (GW1, A1320): a ninth bound value. It is empty for every confirmation that has no packet, and the binding is
	// then the eight-value binding, byte for byte.
	PacketHash string
}

var safe = regexp.MustCompile(`^[A-Za-z0-9_.:@-]+$`)

// ErrUnsafeValue is returned when a bound value is empty or holds a character that would need escaping.
var ErrUnsafeValue = errors.New("confirm: a bound value is empty or holds a character outside A-Z a-z 0-9 _ . : @ -")

type pair struct{ key, value string }

// BindingHash is "sha256:" and the hex SHA-256 of the RFC 8785 canonical form of the eight values: an object with the
// keys in sorted order, no white space, string values. Restricting the values to a character set that JSON never
// escapes makes this canonical form byte-exact without a general canonicaliser.
func BindingHash(in BindingInput) (string, error) {
	pairs := []pair{
		{"capability_id", in.CapabilityID}, {"evidence_set_hash", in.EvidenceSetHash}, {"intent_hash", in.IntentHash},
		{"params_hash", in.ParamsHash}, {"plan_hash", in.PlanHash}, {"policy_version", in.PolicyVersion},
		{"principal_id", in.PrincipalID}, {"target_ref", in.TargetRef},
	}
	if in.PacketHash != "" {
		pairs = append([]pair{{"approval_packet_hash", in.PacketHash}}, pairs...) // sorted: it sorts before every other key
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, p := range pairs {
		if !safe.MatchString(p.value) {
			return "", ErrUnsafeValue
		}
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`"` + p.key + `":"` + p.value + `"`)
	}
	b.WriteByte('}')
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// Request is the bound, expiring record a CONFIRM decision creates.
type Request struct {
	ID          string
	Binding     BindingInput
	Requirement string // SELF, MAKER_CHECKER or ROLE:<role>
	RequesterID string
	// AlsoInitiatedBy is every other principal that stands behind RequesterID in the delegation chain of the action (REQ-TRU-017, SoT §39 approval invariant (a)): the person an agent acts
	// for, and anyone between them. None of them may approve the action either. Empty when the chain is not known or the requester acts alone.
	AlsoInitiatedBy []string
	ExpiresAt       int64
}

// StoredRequest is a request as the store holds it (A607, A612): with its expiry to the precision the database keeps, and whether the DATABASE's own clock says it has expired, that is,
// expires_at is at or before the database's now (a request exactly at its expiry is expired). The database's check is the authority: a caller never rounds its own clock against it.
type StoredRequest struct {
	Request   Request
	ExpiresAt time.Time
	Expired   bool
	// RequestedAt is when the database made the request (its clock, A368 (ii)); the approval evidence's login must be after it (TRU-15). DecisionID is the decision named by the request's
	// approval packet, empty when the request has no packet. Both are read from the store with the request and never from the caller.
	RequestedAt time.Time
	DecisionID  string
}

// Response is the approver's reply.
type Response string

// The two replies.
const (
	Accept  Response = "ACCEPT"
	Decline Response = "DECLINE"
)

// Event is a confirmation event. ApproverID and ApproverRoles come from authentication, never from the request body. For MAKER_CHECKER
// ApproverRoles must carry ApproverRole (the authenticated session's role); a caller that leaves it out gets APPROVER_NOT_ELIGIBLE.
type Event struct {
	RequestID     string
	ApproverID    string
	ApproverRoles []string
	Response      Response
	At            int64
}

// Resolution is what the contract allows to happen next.
type Resolution string

// The resolutions. Only Proceed leads towards a grant, and only through a fresh evaluation.
const (
	Proceed        Resolution = "PROCEED_TO_FRESH_EVALUATION"
	Declined       Resolution = "DECLINED" // REJECT DECLINED_BY_APPROVER
	Expired        Resolution = "EXPIRED"  // CONFIRMATION_EXPIRED
	NotEligible    Resolution = "APPROVER_NOT_ELIGIBLE"
	BindingChanged Resolution = "BINDING_CHANGED" // a new decision, never a grant
	PolicyChanged  Resolution = "POLICY_VERSION_MISMATCH"
	WrongRequest   Resolution = "WRONG_REQUEST"
)

// ApproverRole is the one platform role a MAKER_CHECKER approver holds (TRU-07; it is the value of edge/session.RoleApprover, and
// confirm_test.go compares the two). It is a platform role, not a pack role: ROLE:<role> keeps taking its role from the requirement.
const ApproverRole = "approver"

const (
	// RequirementSelf is the approver requirement of a request its own requester may answer (the contract's SELF); other packages use this name, not the literal.
	RequirementSelf  = "SELF"
	requirementMaker = "MAKER_CHECKER"
	rolePrefix       = "ROLE:"
)

// holds is true when roles has role by exact comparison. An empty role name never matches: no case folding, no trimming.
func holds(roles []string, role string) bool {
	if role == "" {
		return false
	}
	for _, r := range roles {
		if r == role {
			return true
		}
	}
	return false
}

// eligible fails closed: no approver principal, an unknown requirement form or an empty role name is never eligible.
//   - SELF: the requester.
//   - MAKER_CHECKER: a principal who is not an initiator and holds ApproverRole. A requester that was not recorded is a
//     malformed request, so nobody satisfies it.
//   - ROLE:<role>: a holder of that role who is not an initiator (REQ-TRU-017 (a): holding the role never lets the requester, or a principal behind them, approve their own action).
func eligible(req Request, ev Event) bool {
	if ev.ApproverID == "" {
		return false
	}
	switch {
	case req.Requirement == RequirementSelf:
		return ev.ApproverID == req.RequesterID
	case req.Requirement == requirementMaker:
		return mayApprove(req, ev.ApproverID) && holds(ev.ApproverRoles, ApproverRole)
	case strings.HasPrefix(req.Requirement, rolePrefix):
		return mayApprove(req, ev.ApproverID) && holds(ev.ApproverRoles, strings.TrimPrefix(req.Requirement, rolePrefix))
	}
	return false
}

// Resolve applies a confirmation event to its request. fresh is the binding recomputed by the fresh evaluation that an
// ACCEPT triggers. The order is fixed: the request, then expiry, then eligibility, then the reply, then the binding.
func Resolve(req Request, ev Event, fresh BindingInput) (Resolution, error) {
	switch {
	case ev.RequestID != req.ID:
		return WrongRequest, nil
	case ev.At > req.ExpiresAt:
		return Expired, nil
	case !eligible(req, ev):
		return NotEligible, nil
	case ev.Response == Decline:
		return Declined, nil
	case ev.Response != Accept:
		return WrongRequest, nil
	}
	want, err := BindingHash(req.Binding)
	if err != nil {
		return "", err
	}
	got, err := BindingHash(fresh)
	if err != nil {
		return "", err
	}
	switch {
	case got == want:
		return Proceed, nil
	case fresh.PolicyVersion != req.Binding.PolicyVersion:
		return PolicyChanged, nil
	}
	return BindingChanged, nil
}

// MayLeadToGrant is true only for Proceed. Even then a grant comes only from a new ALLOW evaluation (INV-25).
func (r Resolution) MayLeadToGrant() bool { return r == Proceed }
