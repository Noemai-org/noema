package trustpg2

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// Errors of the request store.
var (
	// ErrRequestConflict: the database refused the write because it would break the chain of requests of one action, or answer one request twice differently.
	ErrRequestConflict = errors.New("trustpg2: the request or answer conflicts with what is stored")
	// ErrAlreadyAnswered: the request already has an answer other than a replay of this one (A341: the first answer wins).
	ErrAlreadyAnswered = errors.New("trustpg2: the request was already answered")
	// ErrApprovalReplayed: the approval token's once-only id was already used for another answer in this tenant (A832, migration 0213). Nothing was recorded.
	ErrApprovalReplayed = errors.New("trustpg2: the approval token was already used")
	// ErrSelfApproval: the answerer is the request's requester and the requirement is not SELF (REQ-TRU-017 (a), INV-25). The store refuses it as a second line behind the route. Nothing was recorded.
	ErrSelfApproval = errors.New("trustpg2: the requester cannot answer their own request")
	// ErrRequestSignature: the request has no signature Trust's verifier accepts over its body (A2276): none stored, one that is another body's, a key Trust does not hold, or a store with no verifier. The
	// answer is refused, nothing is stored, and the refusal is recorded (CONFIRMATION_REFUSED, once for each principal and request).
	ErrRequestSignature = errors.New("trustpg2: the request has no valid signature")
	// ErrRequestForm: a field is not in the contract's form, or the context has no deadline.
	ErrRequestForm = errors.New("trustpg2: the request or answer is not in the contract's form")
	// ErrPrincipalColon: a principal or approver id holds a colon. The Record's actor is <kind>:<id> (A761), so such an id cannot be recorded as an actor: the store refuses it, and the caller can tell
	// this refusal from any other form error (TRU-25, A1836). It is an ErrRequestForm too.
	ErrPrincipalColon = fmt.Errorf("%w: a principal id holds a colon, which the actor <kind>:<id> cannot carry (A761)", ErrPrincipalForm)
	// ErrPrincipalForm: a principal or approver id is outside the one principal id format (platform/principalid), a colon included (ErrPrincipalColon is one of these). The route refuses it explicitly and never
	// reports it as an outage (TRU-RELEASE-2). It is an ErrRequestForm too.
	ErrPrincipalForm = fmt.Errorf("%w: a principal id is outside the principal id format", ErrRequestForm)
	// ErrRequestExpired: the request had already expired on the DATABASE clock when the answer arrived (A368 (iv)). Nothing was recorded.
	ErrRequestExpired = errors.New("trustpg2: the request has expired")
	// ErrRequestSuperseded: a newer request replaced this one, so an answer to it is refused (A368 (iv)). Nothing was recorded.
	ErrRequestSuperseded = errors.New("trustpg2: the request was superseded")
	// ErrNotExpired: the request cannot be expired now: it has not expired yet on the database clock, or it does not exist. For the caller both are the same answer (REQ-TRU-003), so
	// nobody retries on it.
	ErrNotExpired = errors.New("trustpg2: the request has not expired")
	// ErrRequestNotBuilt is the red-commit stub's answer.
	ErrRequestNotBuilt = errors.New("trustpg2: not built")
)

// AnswerRecord is an approver's answer as stored.
type AnswerRecord struct {
	EventID string
	Event   confirm.Event
}

// RequestRecord is a stored request with its first answer, if any.
type RequestRecord struct {
	Request confirm.Request
	Answer  *AnswerRecord
	// Signed is true only when the verifier accepted the signature Trust put on the request, over the body rebuilt from the stored row (A2276).
	Signed bool
}

// AnswerInput is an approver's answer, with the identity and roles the authenticated session gave (INV-12).
type AnswerInput struct {
	TenantID   string
	RequestID  string
	ApproverID string
	Roles      []string
	Response   confirm.Response
	// ApproverKind is the actor kind of the Record event of the answer: the role the session gave the answerer (a principal kind of the Record's actors table, such as approver or
	// customer), never a request field (INV-12, A724).
	ApproverKind string
	// StandingLabel is the label of the standing source that showed the approver in force, when it was the synthetic source (A1787: "revocation not tested against a real source"); empty for a real source.
	// It is recorded in CONFIRMATION_RECEIVED, never taken from the request.
	StandingLabel string
	// ApprovalJTI is the once-only id of the approval token that earned an ACCEPT (TRU-15); empty when no token was used. The database keeps it unique per tenant.
	ApprovalJTI string
	// Approval is what the evidence of that token showed (TRU-15), for the Record; nil when no token was used. Only an ACCEPT with a token id carries it, and its binding hash must be the
	// stored request's: anything else is refused and nothing is stored.
	Approval *confirm.ApprovalFacts
	// There is no time field: answered_at is the database's now() (A368 (ii)). The store records the roles as the session gave them and does not re-check eligibility: the route is the check.
}

// ReceivedEvent and ExpiredEvent are what the Record gets (CONFIRMATION_RECEIVED, CONFIRMATION_EXPIRED). CONFIRMATION_REQUESTED is the Recorder's: its Writer appends it in the
// transaction of the CONFIRM decision (A552), so this store never does.
type (
	ReceivedEvent struct {
		TenantID, CorrelationID, RequestID, EventID, ApproverID, ApproverKind string
		Accepted                                                              bool
		Approval                                                              *confirm.ApprovalFacts // nil when the answer was admitted without approval evidence
		StandingLabel                                                         string                 // A1787: set only when the synthetic standing source answered
	}
	// RefusedEvent is a refused answer attributable to a verified principal (A1789): SECURITY_EVENT CONFIRMATION_REFUSED.
	RefusedEvent struct {
		TenantID, CorrelationID, RequestID, PrincipalID, PrincipalKind, Reason string
	}
	ExpiredEvent struct{ TenantID, CorrelationID, RequestID string }
)

// RequestEvents appends the Record events of the path in the store's own transaction (A710, A724): the store passes its transaction, so the event and the row commit together or not at
// all. If the append fails, nothing is stored.
type RequestEvents interface {
	Received(ctx context.Context, tx pgx.Tx, e ReceivedEvent) error
	Expired(ctx context.Context, tx pgx.Tx, e ExpiredEvent) error
	Refused(ctx context.Context, tx pgx.Tx, e RefusedEvent) error
}

// Requests stores confirmation requests and answers (migration 0032) as the Trust login of one tenant.
type Requests struct {
	Pool   *pgxpool.Pool
	IDs    *ids.Generator
	Events RequestEvents
	// Verifier checks the signature Trust put on a request's body when it made the request (A2276; SoT §47.4). Without one, every answer is refused: a store that cannot verify does not accept (fail closed).
	Verifier RequestVerifier
}

// RequestVerifier is what the store holds of Trust's identity: the check of a request's signature, and nothing that signs (INV-29). trust/grants.Verifier is one.
type RequestVerifier interface {
	VerifyConfirmationRequestBody(b grants.ConfirmationRequestBody, sig contracts.CommonV1Sig) error
}

// signatureOK is true only when the row carries a signature and key ID and the verifier accepts them over the body rebuilt from the row itself.
func (r Requests) signatureOK(body grants.ConfirmationRequestBody, sig, kid *string) bool {
	if r.Verifier == nil || sig == nil || kid == nil {
		return false
	}
	return r.Verifier.VerifyConfirmationRequestBody(body, contracts.CommonV1Sig{KeyId: *kid, Value: *sig}) == nil
}

var (
	safeRe        = regexp.MustCompile(`^[A-Za-z0-9_.:@-]+$`)
	kindRe        = regexp.MustCompile(`^[a-z]+$`)
	requestIDRe   = regexp.MustCompile(`^cfr_[0-9A-Za-z]{2,32}$`)
	requirementRe = regexp.MustCompile(`^(SELF|MAKER_CHECKER|ROLE:[A-Za-z0-9_.-]+)$`)
)

func hasDeadline(ctx context.Context) bool {
	_, ok := ctx.Deadline()
	return ok
}

// SQLSTATEs of migration 0032's typed refusals (class 23, integrity constraint violation).
const (
	codeExpired    = "23E01"
	codeSuperseded = "23S01"
)

// mapErr turns a refusal of the database's integrity checks into ErrRequestConflict, and the two typed refusals of an answer into their errors; any other error is wrapped as it is.
// approvalJTIKey is the unique constraint of migration 0213.
const approvalJTIKey = "confirmation_answer_approval_jti_key"

func mapErr(what string, err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case codeExpired:
			return fmt.Errorf("%w: %s", ErrRequestExpired, what)
		case codeSuperseded:
			return fmt.Errorf("%w: %s", ErrRequestSuperseded, what)
		}
		if pe.Code == "23505" && pe.ConstraintName == approvalJTIKey {
			return fmt.Errorf("%w: %s", ErrApprovalReplayed, what)
		}
	}
	if errors.As(err, &pe) && len(pe.Code) >= 2 && pe.Code[:2] == "23" {
		return fmt.Errorf("%w: %s: %s", ErrRequestConflict, what, pe.Message)
	}
	return fmt.Errorf("trustpg2: %s: %w", what, err)
}

func (r Requests) ready() error {
	if r.Pool == nil || r.IDs == nil || r.Events == nil {
		return fmt.Errorf("%w: the store needs a pool, an ID generator and the Record events", ErrRequestForm)
	}
	return nil
}

// Latest is the newest request of the intent of the principal, with its answer: a request has at most one (UNIQUE (tenant_id, confirmation_request_id)), so there is no "first" to order by a time. The intent version is not part of the filter: a new version has a new intent hash, which
// is a binding change and is answered by a request that supersedes this one.
func (r Requests) Latest(ctx context.Context, tenantID, principalID, intentID string, _ int) (RequestRecord, bool, error) {
	if !hasDeadline(ctx) || r.Pool == nil || !safeRe.MatchString(tenantID) || !safeRe.MatchString(principalID) || !safeRe.MatchString(intentID) {
		return RequestRecord{}, false, ErrRequestForm
	}
	var (
		out     RequestRecord
		expires time.Time
	)
	b := &out.Request.Binding
	var binding string
	var sig, kid *string
	err := r.Pool.QueryRow(ctx, `SELECT confirmation_request_id, principal_id, intent_hash, capability_id, target_ref, params_hash, evidence_set_hash, plan_hash, policy_version,
			requirement, requester_id, expires_at, COALESCE(approval_packet_hash, ''), binding_hash, signature, sig_key_id
		FROM confirmation_request WHERE tenant_id = $1 AND principal_id = $2 AND intent_id = $3
		ORDER BY requested_at DESC, confirmation_request_id DESC LIMIT 1`, tenantID, principalID, intentID).
		Scan(&out.Request.ID, &b.PrincipalID, &b.IntentHash, &b.CapabilityID, &b.TargetRef, &b.ParamsHash, &b.EvidenceSetHash, &b.PlanHash, &b.PolicyVersion,
			&out.Request.Requirement, &out.Request.RequesterID, &expires, &b.PacketHash, &binding, &sig, &kid)
	if errors.Is(err, pgx.ErrNoRows) {
		return RequestRecord{}, false, nil
	}
	if err != nil {
		return RequestRecord{}, false, fmt.Errorf("trustpg2: read the request: %w", err)
	}
	out.Request.ExpiresAt = expires.Unix()
	out.Signed = r.signatureOK(grants.ConfirmationRequestBody{TenantID: tenantID, PrincipalID: b.PrincipalID, RequesterID: out.Request.RequesterID, IntentID: intentID, ConfirmationRequestID: out.Request.ID,
		BindingHash: binding, ApprovalPacketHash: b.PacketHash, CapabilityID: b.CapabilityID, ApproverRequirement: out.Request.Requirement, ExpiresAt: grants.RequestExpiry(expires)}, sig, kid)
	var (
		a  AnswerRecord
		at time.Time
	)
	err = r.Pool.QueryRow(ctx, `SELECT confirmation_event_id, approver_id, approver_roles, response, answered_at FROM confirmation_answer
		WHERE tenant_id = $1 AND confirmation_request_id = $2`, tenantID, out.Request.ID).
		Scan(&a.EventID, &a.Event.ApproverID, &a.Event.ApproverRoles, &a.Event.Response, &at)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return RequestRecord{}, false, fmt.Errorf("trustpg2: read the answer: %w", err)
	default:
		a.Event.RequestID, a.Event.At = out.Request.ID, at.Unix()
		out.Answer = &a
	}
	return out, true, nil
}

// Lookup is the request the ID names, for this tenant only (A550: the request-by-id read of the confirmation route). It is a read: no event, no write. A request of another tenant (row
// security hides it, and the tenant is in the predicate too), an unknown ID and a request the store does not hold are the same answer, not found (REQ-TRU-003). A malformed tenant or ID
// and a context with no deadline are ErrRequestForm. The request is returned as stored, with its expiry at the database's precision and the database's own verdict on it (A607, A612):
// whether it was answered or superseded is the answer path's to decide (A368 (iv)).
func (r Requests) Lookup(ctx context.Context, tenantID, requestID string) (confirm.StoredRequest, bool, error) {
	return r.lookup(ctx, tenantID, requestID, nil)
}

// lookup is Lookup judged at `at` instead of the database's now(), for the boundary tests only (export_test.go); Lookup passes nil.
func (r Requests) lookup(ctx context.Context, tenantID, requestID string, at *time.Time) (confirm.StoredRequest, bool, error) {
	if !hasDeadline(ctx) || r.Pool == nil || !safeRe.MatchString(tenantID) || !requestIDRe.MatchString(requestID) {
		return confirm.StoredRequest{}, false, ErrRequestForm
	}
	var (
		out     confirm.StoredRequest
		expires time.Time
	)
	b := &out.Request.Binding
	// The verdict is the database's: expires_at at or before its now() (or the instant a test names) is expired, so a request exactly at its expiry is expired (A607, A612). The expiry
	// comes back as timestamptz, at the microsecond precision the database keeps; nothing here is rounded.
	err := r.Pool.QueryRow(ctx, `SELECT confirmation_request_id, principal_id, intent_hash, capability_id, target_ref, params_hash, evidence_set_hash, plan_hash, policy_version,
			requirement, requester_id, expires_at, expires_at <= COALESCE($3::timestamptz, now()), COALESCE(approval_packet_hash, ''),
			requested_at, COALESCE((SELECT p.packet_json::jsonb ->> 'decision_id' FROM approval_packet p WHERE p.tenant_id = r.tenant_id AND p.confirmation_request_id = r.confirmation_request_id), '')
		FROM confirmation_request r WHERE r.tenant_id = $1 AND r.confirmation_request_id = $2`, tenantID, requestID, at).
		Scan(&out.Request.ID, &b.PrincipalID, &b.IntentHash, &b.CapabilityID, &b.TargetRef, &b.ParamsHash, &b.EvidenceSetHash, &b.PlanHash, &b.PolicyVersion, &out.Request.Requirement, &out.Request.RequesterID, &expires, &out.Expired, &b.PacketHash, &out.RequestedAt, &out.DecisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return confirm.StoredRequest{}, false, nil
	}
	if err != nil {
		return confirm.StoredRequest{}, false, fmt.Errorf("trustpg2: read the request: %w", err)
	}
	out.ExpiresAt = expires.UTC()
	out.RequestedAt = out.RequestedAt.UTC()
	out.Request.ExpiresAt = expires.Unix() // the whole-second form for confirm.Resolve; the verdict above, not this, decides expiry
	return out, true, nil
}

// IntentOf is the correlation and the intent reference (`<intent_id>@<intent_version>`) a request was made for (case 8; INV-25): what the continuation of an answered request needs, read from
// the stored request and never from the caller. It is a read for this tenant only; an unknown ID, another tenant's and one the store does not hold are the same answer, not found. A malformed
// tenant or ID and a context with no deadline are ErrRequestForm.
func (r Requests) IntentOf(ctx context.Context, tenantID, requestID string) (correlationID, intentRef string, found bool, err error) {
	if !hasDeadline(ctx) || r.Pool == nil || !safeRe.MatchString(tenantID) || !requestIDRe.MatchString(requestID) {
		return "", "", false, ErrRequestForm
	}
	var intentID string
	var version int
	err = r.Pool.QueryRow(ctx, `SELECT correlation_id, intent_id, intent_version FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2`, tenantID, requestID).Scan(&correlationID, &intentID, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("trustpg2: read the request's intent: %w", err)
	}
	return correlationID, fmt.Sprintf("%s@%d", intentID, version), true, nil
}

// Expire records CONFIRMATION_EXPIRED for the request, once, and only when the request has expired by the clock.
func (r Requests) Expire(ctx context.Context, tenantID, requestID string) error {
	if err := r.ready(); err != nil {
		return err
	}
	if !hasDeadline(ctx) || !safeRe.MatchString(tenantID) || !requestIDRe.MatchString(requestID) {
		return ErrRequestForm
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("trustpg2: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var correlation string
	err = tx.QueryRow(ctx, `SELECT correlation_id FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2`, tenantID, requestID).Scan(&correlation)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: no such request", ErrNotExpired)
	}
	if err != nil {
		return fmt.Errorf("trustpg2: read the request: %w", err)
	}
	// the expiry is decided by the database clock in this statement (A368 (ii)); observed_at is the database's now(), set by the trigger of 0032
	tag, err := tx.Exec(ctx, `INSERT INTO confirmation_expiry (tenant_id, confirmation_request_id)
		SELECT tenant_id, confirmation_request_id FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2 AND expires_at <= now()
		ON CONFLICT (tenant_id, confirmation_request_id) DO NOTHING`, tenantID, requestID)
	if err != nil {
		return mapErr("store the expiry", err)
	}
	if tag.RowsAffected() == 0 {
		var recorded bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM confirmation_expiry WHERE tenant_id = $1 AND confirmation_request_id = $2)`, tenantID, requestID).Scan(&recorded); err != nil {
			return fmt.Errorf("trustpg2: read the expiry: %w", err)
		}
		if !recorded {
			return ErrNotExpired
		}
		return nil // recorded before
	}
	if err := r.Events.Expired(ctx, tx, ExpiredEvent{TenantID: tenantID, CorrelationID: correlation, RequestID: requestID}); err != nil {
		return fmt.Errorf("trustpg2: record CONFIRMATION_EXPIRED: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("trustpg2: commit: %w", err)
	}
	return nil
}

// Answer stores the first answer to a request (A341: the first answer wins) and returns its event ID. A replay by the same approver with the same response returns the stored event ID and
// records nothing; any other second answer, by this or another approver, is ErrAlreadyAnswered. An answer to a request that expired on the database clock is ErrRequestExpired, and one to a
// request that has a successor is ErrRequestSuperseded (A368 (iv)): the database decides both in the insert, so no Go clock is involved and a concurrent supersede cannot slip between.
func (r Requests) Answer(ctx context.Context, a AnswerInput) (string, error) {
	if err := r.ready(); err != nil {
		return "", err
	}
	if strings.Contains(a.ApproverID, ":") {
		return "", ErrPrincipalColon
	}
	if a.ApproverID != "" && !principalid.Valid(a.ApproverID) {
		return "", ErrPrincipalForm
	}
	if !hasDeadline(ctx) || !safeRe.MatchString(a.TenantID) || !requestIDRe.MatchString(a.RequestID) || !principalid.Valid(a.ApproverID) ||
		(a.Response != confirm.Accept && a.Response != confirm.Decline) {
		return "", ErrRequestForm
	}
	if !kindRe.MatchString(a.ApproverKind) {
		return "", ErrRequestForm
	}
	if (a.Approval == nil) != (a.ApprovalJTI == "") || (a.Approval != nil && (!a.Approval.Valid() || a.Response != confirm.Accept)) { // a token is stored with its evidence, or neither is
		return "", ErrRequestForm
	}
	roles := make([]string, 0, len(a.Roles))
	for _, role := range a.Roles {
		if !safeRe.MatchString(role) {
			return "", ErrRequestForm
		}
		roles = append(roles, role)
	}
	event, err := r.IDs.ID("cfe")
	if err != nil {
		return "", fmt.Errorf("trustpg2: make an event ID: %w", err)
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("trustpg2: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var correlation, requirement, requester, binding, packet, capability, principal, intent string
	var expires time.Time
	var sig, kid *string
	err = tx.QueryRow(ctx, `SELECT correlation_id, requirement, requester_id, binding_hash, COALESCE(approval_packet_hash, ''), capability_id, expires_at, signature, sig_key_id, principal_id, intent_id
		FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2`, a.TenantID, a.RequestID).Scan(&correlation, &requirement, &requester, &binding, &packet, &capability, &expires, &sig, &kid, &principal, &intent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: no such request", ErrRequestConflict)
	}
	if err != nil {
		return "", fmt.Errorf("trustpg2: read the request: %w", err)
	}
	// A2276: the answer is taken only for a request Trust signed. The signature is checked against the body rebuilt from this very row, in the answer's own transaction. A request with none (also one made
	// before migration 0229), another body's, a key Trust does not hold, or a store with no verifier is refused: the answer's transaction is dropped, and the refusal is recorded in its own (once for each
	// principal and request) as CONFIRMATION_REFUSED of reason CONFIRMATION_BINDING_MISMATCH.
	if !r.signatureOK(grants.ConfirmationRequestBody{TenantID: a.TenantID, PrincipalID: principal, RequesterID: requester, IntentID: intent, ConfirmationRequestID: a.RequestID, BindingHash: binding,
		ApprovalPacketHash: packet, CapabilityID: capability, ApproverRequirement: requirement, ExpiresAt: grants.RequestExpiry(expires)}, sig, kid) {
		_ = tx.Rollback(ctx)
		if _, nerr := r.NoteRefusal(ctx, RefusalInput{TenantID: a.TenantID, RequestID: a.RequestID, PrincipalID: a.ApproverID, PrincipalKind: a.ApproverKind, Reason: confirm.RefusalBindingMismatch}); nerr != nil {
			return "", errors.Join(ErrRequestSignature, nerr)
		}
		return "", ErrRequestSignature
	}
	if a.Approval != nil && a.Approval.BindingHash != binding {
		return "", fmt.Errorf("%w: the approval is for another action", ErrRequestConflict)
	}
	// REQ-TRU-017 (a), INV-25: a second line behind the route. Only a SELF request is answered by its requester; for any other requirement the requester, and a request that does not name one,
	// answer nothing (the same rule as trust/confirm). The refusal is read in the answer's own transaction, so no answer can slip in between.
	if requirement != confirm.RequirementSelf && (requester == "" || a.ApproverID == requester) {
		return "", ErrSelfApproval
	}
	tag, err := tx.Exec(ctx, `INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles, approval_jti)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')) ON CONFLICT (tenant_id, confirmation_request_id) DO NOTHING`,
		a.TenantID, event, a.RequestID, string(a.Response), a.ApproverID, roles, a.ApprovalJTI)
	if err != nil {
		return "", mapErr("store the answer", err)
	}
	if tag.RowsAffected() == 0 {
		var stored, response, approver string
		if err := tx.QueryRow(ctx, `SELECT confirmation_event_id, response, approver_id FROM confirmation_answer WHERE tenant_id = $1 AND confirmation_request_id = $2`,
			a.TenantID, a.RequestID).Scan(&stored, &response, &approver); err != nil {
			return "", fmt.Errorf("trustpg2: read the stored answer: %w", err)
		}
		// the first answer wins (A341): only the same approver's same response is a replay; anything else is ErrAlreadyAnswered
		if approver != a.ApproverID || response != string(a.Response) {
			return "", ErrAlreadyAnswered
		}
		return stored, nil
	}
	if err := r.Events.Received(ctx, tx, ReceivedEvent{TenantID: a.TenantID, CorrelationID: correlation, RequestID: a.RequestID, EventID: event, ApproverID: a.ApproverID, ApproverKind: a.ApproverKind,
		Accepted: a.Response == confirm.Accept, Approval: a.Approval, StandingLabel: a.StandingLabel}); err != nil {
		return "", fmt.Errorf("trustpg2: record CONFIRMATION_RECEIVED: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("trustpg2: commit: %w", err)
	}
	return event, nil
}

// RefusalInput is a refused answer to record. Every member is the session's or the store's own, never a request field (INV-12).
type RefusalInput struct {
	TenantID      string
	RequestID     string
	PrincipalID   string
	PrincipalKind string // the actor kind the session gave, as for an answer
	Reason        string // confirm.RefusalApproverNotEligible (a route refusal) or confirm.RefusalBindingMismatch (a request that fails its signature, A2276)
}

// NoteRefusal records a refused answer as SECURITY_EVENT CONFIRMATION_REFUSED at most once for each principal and request (A1789: not one Record line for each attempt). The mark and the event are
// written in one transaction (the Record first, EC-E16): a failed append leaves no mark. It returns true only when it recorded; false for a repeat and for a request this tenant does not hold (nothing is
// recorded for a guess). A form that is not the contract's is ErrRequestForm.
func (r Requests) NoteRefusal(ctx context.Context, in RefusalInput) (bool, error) {
	if err := r.ready(); err != nil {
		return false, err
	}
	if strings.Contains(in.PrincipalID, ":") {
		return false, ErrPrincipalColon
	}
	if in.PrincipalID != "" && !principalid.Valid(in.PrincipalID) {
		return false, ErrPrincipalForm
	}
	if !hasDeadline(ctx) || !safeRe.MatchString(in.TenantID) || !requestIDRe.MatchString(in.RequestID) || !principalid.Valid(in.PrincipalID) ||
		!kindRe.MatchString(in.PrincipalKind) || (in.Reason != confirm.RefusalApproverNotEligible && in.Reason != confirm.RefusalBindingMismatch) {
		return false, ErrRequestForm
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("trustpg2: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var correlation string
	err = tx.QueryRow(ctx, `SELECT correlation_id FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2`, in.TenantID, in.RequestID).Scan(&correlation)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // not this tenant's request: a guess is counted by the caller's metric and never recorded
	}
	if err != nil {
		return false, fmt.Errorf("trustpg2: read the request: %w", err)
	}
	tag, err := tx.Exec(ctx, `INSERT INTO confirmation_refusal_noted (tenant_id, confirmation_request_id, principal_id) VALUES ($1, $2, $3) ON CONFLICT (tenant_id, confirmation_request_id, principal_id) DO NOTHING`,
		in.TenantID, in.RequestID, in.PrincipalID)
	if err != nil {
		return false, mapErr("note the refusal", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil // noted before: one line for each principal and request
	}
	if err := r.Events.Refused(ctx, tx, RefusedEvent{TenantID: in.TenantID, CorrelationID: correlation, RequestID: in.RequestID, PrincipalID: in.PrincipalID, PrincipalKind: in.PrincipalKind, Reason: in.Reason}); err != nil {
		return false, fmt.Errorf("trustpg2: record CONFIRMATION_REFUSED: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("trustpg2: commit: %w", err)
	}
	return true, nil
}
