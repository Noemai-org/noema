package recorder

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// NewConfirmationRequest is the confirmation request a CONFIRM decision creates (SoT 43.2a, REQ-TRU-009). The first eight values are the binding (ConfirmationBindingEvidenceHash is the
// content digest of A435, which the payload and the contract call evidence_set_hash); the writer computes the binding
// hash from them with trust/confirm.BindingHash and mints the cfr_ ID itself, so neither is ever taken from the caller. Requirement is the contract's approver requirement (SELF,
// MAKER_CHECKER or ROLE:<role>), RequesterID the principal that asked (the admitted intent's, INV-12) and ExpiresAt the expiry in Unix seconds on the writer's clock, from which the writer takes
// only the request's TTL: the stored expiry is the database's clock plus that TTL (A552).
type NewConfirmationRequest struct {
	PrincipalID                     string
	IntentHash                      string
	CapabilityID                    string
	TargetRef                       string
	ParamsHash                      string
	ConfirmationBindingEvidenceHash string
	PlanHash                        string
	PolicyVersion                   string
	Requirement                     string
	RequesterID                     string
	ExpiresAt                       int64
	// Packet, when set, is what the approval packet of this request is made of (A1337): the writer builds the packet in the request's own transaction, hashes it, binds the hash as the ninth
	// value and stores it beside the request. Nil means a request with no packet, and its binding is the eight values, byte for byte.
	Packet *PacketSpec
}

// PacketSpec is what the writer needs, beyond the request's own bound values, to build the approval packet (trust/approvalpacket). Every text is from the pack and every figure is the one
// step's magnitude: the writer takes nothing from a model. AmountMinor and Currency are the money the one write step moves, ExecutedParam the grant parameter that holds it (A954) and
// DerivationLabel the pack's label of the one line that derives it.
type PacketSpec struct {
	Summary         string
	ReasonCode      string
	SlotStatus      string
	ConnectorTier   string
	RiskSignals     []string
	OnApprove       string
	OnDecline       string
	DerivationLabel string
	ExecutedParam   string
	Currency        string
	AmountMinor     int64
	// NonMonetary asks for the packet of a write that moves no money (version 3, A1598): it has no amount, so Currency, AmountMinor and ExecutedParam must be empty, or the packet is refused.
	NonMonetary bool
}

var (
	// requirementRe is the contract's ApproverRequirement (enums.v1.json): SELF, MAKER_CHECKER or ROLE:<role>.
	requirementRe = regexp.MustCompile(`^(?:SELF|MAKER_CHECKER|ROLE:[a-z][a-z0-9_]*)$`)
	// requesterRe is the character set of a bound identifier (the one trust/confirm accepts); the requester is not bound but it is recorded, so it holds the same.
	requesterRe = regexp.MustCompile(`^[A-Za-z0-9_.:@-]+$`)
)

// bindingOfRequest is the binding hash of the request's eight values (trust/confirm.BindingHash, SoT 43.2a). The writer computes it; a caller never supplies one.
func bindingOfRequest(c *NewConfirmationRequest, packetHash string) (string, error) {
	return confirm.BindingHash(confirm.BindingInput{PrincipalID: c.PrincipalID, IntentHash: c.IntentHash, CapabilityID: c.CapabilityID, TargetRef: c.TargetRef, ParamsHash: c.ParamsHash,
		EvidenceSetHash: c.ConfirmationBindingEvidenceHash, PlanHash: c.PlanHash, PolicyVersion: c.PolicyVersion, PacketHash: packetHash})
}

// checkRequest refuses, before anything is written, a request that cannot be honoured: one on a decision that is not a CONFIRM (only a CONFIRM creates a request); a hash that is
// not in the contract's form; an intent hash other than the decision's own, or a policy version other than the composite of every policy version of the decision's basis
// (decide.CompositePolicyVersion, A341 interim; the later ALLOW recomputes the binding from those, so a request bound to others could never be accepted); a value the binding cannot carry; a requirement outside the contract's enum; no requester; and an expiry that is not
// after the writer's own clock (REQ-TRU-009).
func (w *Writer) checkRequest(r Request, basis decide.Basis) error {
	c := r.ConfirmationRequest
	composite, err := basis.CompositePolicyVersion()
	if err != nil {
		return fmt.Errorf("%w: the policy versions of the basis cannot be bound: %v", ErrRequest, err)
	}
	if r.Decision.Outcome() != decide.Confirm {
		return fmt.Errorf("%w: only a CONFIRM creates a confirmation request", ErrRequest)
	}
	switch {
	case !hashRe.MatchString(c.IntentHash), !hashRe.MatchString(c.ParamsHash), !hashRe.MatchString(c.ConfirmationBindingEvidenceHash), !hashRe.MatchString(c.PlanHash):
		return fmt.Errorf("%w: a bound hash of the confirmation request is not in the contract's form", ErrRequest)
	case c.IntentHash != string(r.IntentHash):
		return fmt.Errorf("%w: the confirmation request binds another intent hash than the decision", ErrRequest)
	case c.PolicyVersion != composite:
		return fmt.Errorf("%w: the confirmation request binds another policy version than the composite of the decision's policy versions", ErrRequest)
	case !requirementRe.MatchString(c.Requirement):
		return fmt.Errorf("%w: the approver requirement is not one of the contract's", ErrRequest)
	case !requesterRe.MatchString(c.RequesterID):
		return fmt.Errorf("%w: the requester is missing or not an identifier", ErrRequest)
	case c.ExpiresAt <= w.Clock.Now().Unix():
		return fmt.Errorf("%w: the confirmation request does not expire after now", ErrRequest)
	case ceilingSeconds(w.ConfirmationTTLCeiling) <= 0:
		return fmt.Errorf("%w: no confirmation TTL ceiling is configured", ErrRequest)
	case c.ExpiresAt-w.Clock.Now().Unix() > ceilingSeconds(w.ConfirmationTTLCeiling):
		return fmt.Errorf("%w: the confirmation request lives longer than the pack's TTL ceiling", ErrRequest)
	}
	if _, err := bindingOfRequest(c, ""); err != nil {
		return fmt.Errorf("%w: the binding cannot be computed: %v", ErrRequest, err)
	}
	return nil
}

// confirmationRequested is the payload of CONFIRMATION_REQUESTED: everything the request holds, as identifiers, hashes and the expiry as a timestamp, so that the confirmation store
// can rebuild the request from this event and recompute the binding of an answer (SoT 43.2a). No display text and no amount is carried (REQ-AUD-003).
//
// The policy_version member is the policy version of the binding: the composite "sha256:<hex>" (decide.CompositePolicyVersion, A341 and A367), checked equal to the basis's by
// checkRequest. It is a content-hash typed value, which the payload guard (A184) exempts whole although its hex holds a run of more than four digits; the guard is not changed.
func confirmationRequested(c *NewConfirmationRequest, requestID, decisionID, binding, packetHash string, expires time.Time) map[string]any {
	out := map[string]any{"confirmation_request_id": requestID, "decision_id": decisionID, "binding_hash": binding, "principal_id": c.PrincipalID, "intent_hash": c.IntentHash,
		"capability_id": c.CapabilityID, "target_ref": c.TargetRef, "params_hash": c.ParamsHash, "evidence_set_hash": c.ConfirmationBindingEvidenceHash, "plan_hash": c.PlanHash,
		"policy_version": c.PolicyVersion, "approver_requirement": c.Requirement, "requester_id": c.RequesterID, "expires_at": string(stamp(expires))}
	if packetHash != "" {
		out["approval_packet_hash"] = packetHash
	}
	return out
}

// insertRequest writes the confirmation_request row of a CONFIRM in the caller's transaction (A552) and returns the expiry the database gave it. The expiry is the DATABASE clock plus the
// request's TTL (migration 0032, A368 (ii)); the TTL is the request's expiry on the writer's clock minus the writer's clock, read once by the caller for the packet and the request both. The row names the
// head of the action's chain (the request no other supersedes, for the same tenant, intent, capability and target) as its predecessor, so a fresh request after an expiry or an answer
// keeps the chain linear; the database's own trigger refuses a successor of a request that is open, and a race for the successor slot is the unique key's: both are ErrConfirmationRequestOpen.
func (w *Writer) insertRequest(ctx context.Context, tx pgx.Tx, r Request, requestID, binding, packetHash string, intentVersion int, ttl int64) (time.Time, error) {
	c := r.ConfirmationRequest
	if ttl < 1 {
		return time.Time{}, fmt.Errorf("%w: the confirmation request does not expire after now", ErrRequest)
	}
	var supersedes *string
	var head string
	err := tx.QueryRow(ctx, `SELECT q.confirmation_request_id FROM confirmation_request q WHERE q.tenant_id = $1 AND q.intent_id = $2 AND q.capability_id = $3 AND q.target_ref = $4
		AND NOT EXISTS (SELECT 1 FROM confirmation_request s WHERE s.tenant_id = q.tenant_id AND s.supersedes_request_id = q.confirmation_request_id)`,
		r.TenantID, r.IntentID, c.CapabilityID, c.TargetRef).Scan(&head)
	switch {
	case err == nil:
		supersedes = &head
	case !errors.Is(err, pgx.ErrNoRows):
		return time.Time{}, fmt.Errorf("%sread the head of the request chain: %w", errPrefix, err)
	}
	// A2276: the row is immutable and its expiry is the database's clock plus the TTL, so the expiry is read first, from the same expression (now() is the transaction's one instant), the body is
	// signed with it, and the INSERT writes that expiry with the signature: the signature and the row cannot disagree. Trust's signer is required; one that fails writes no request (fail closed).
	var expires time.Time
	if err := tx.QueryRow(ctx, `SELECT now() + ($1::bigint * interval '1 second')`, ttl).Scan(&expires); err != nil {
		return time.Time{}, fmt.Errorf("%sread the request's expiry: %w", errPrefix, err)
	}
	sig, err := grants.SignConfirmationRequestBody(ctx, w.Signer, grants.ConfirmationRequestBody{TenantID: r.TenantID, PrincipalID: c.PrincipalID, RequesterID: c.RequesterID, IntentID: r.IntentID, ConfirmationRequestID: requestID, BindingHash: binding, ApprovalPacketHash: packetHash,
		CapabilityID: c.CapabilityID, ApproverRequirement: c.Requirement, ExpiresAt: grants.RequestExpiry(expires)})
	if err != nil {
		return time.Time{}, fmt.Errorf("%ssign the confirmation request: %w", errPrefix, err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id,
			target_ref, params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at, supersedes_request_id, approval_packet_hash, signature, sig_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21) RETURNING expires_at`,
		r.TenantID, requestID, r.CorrelationID, r.IntentID, intentVersion, c.PrincipalID, c.IntentHash, c.CapabilityID, c.TargetRef, c.ParamsHash, c.ConfirmationBindingEvidenceHash, c.PlanHash,
		c.PolicyVersion, binding, c.Requirement, c.RequesterID, expires, supersedes, nullIfEmpty(packetHash), sig.Value, sig.KeyId).Scan(&expires); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == pgUniqueViolation || pg.Code == pgIntegrityViolation) {
			return time.Time{}, ErrConfirmationRequestOpen
		}
		return time.Time{}, fmt.Errorf("%sinsert the confirmation request: %w", errPrefix, err)
	}
	return expires, nil
}

// ceilingSeconds is the confirmation TTL ceiling in whole seconds, clamped to the platform bound (A758, interim, relayed): the TTL and the ceiling are compared as integer seconds, never as a
// time.Duration, whose product with a far-future expiry (the year 2400) wraps. A zero or negative ceiling stays at or below zero: no ceiling is configured.
func ceilingSeconds(d time.Duration) int64 {
	secs := int64(d / time.Second)
	if max := int64(ceilings.MaxConfirmationTTLMillis) / int64(time.Second/time.Millisecond); secs > max {
		return max
	}
	return secs
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
