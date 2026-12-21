package proposalgateway

// BEN-39 P7b: the SECURITY_EVENT of a refused proposal (A1510 items 2 and 5; A1497 item 1 as A1510 narrows it; A1518; record-event.v6 SecurityKind; REQ-SEC-001,
// REQ-SEC-003, REQ-AUD-001; INV-12, INV-21, AGENT-13, AGENT-16). A refusal of POST /v1/proposals after the agent session is valid (the middleware verified the
// agent token) appends one SECURITY_EVENT, of the kind record-event.v6 gives that refusal; a refusal no kind covers appends none. Nothing is appended for a
// request refused before the session: the middleware's refusals stay out of the Record. The events are limited per agent: they are counted from the Record (the
// only store, INV-30) under a per-agent lock, in the same transaction as the append, against a configured limit with no default (Limits.SecurityEvents). The
// event never changes the reply: a suppressed event, or one the Record could not take, leaves the refusal as it is, never an acceptance.
//
// The event names the represented principal as its actor (D2: limits and attribution stay on the principal), the agent as its object, the request's
// correlation, and its kind. Its payload is empty: record-event.v6 defines no SECURITY_EVENT payload, and the event carries no token, signature, key, body or
// stated reasoning (AGENT-13).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const eventSecurity = "SECURITY_EVENT"

// The SecurityKinds of record-event.v6 the proposal path writes, and the refusal each records. A refusal that none of them covers writes no SECURITY_EVENT.
const (
	kindSignatureInvalid  = "SIGNATURE_INVALID"          // the proposal signature is absent, malformed, stale or does not verify, or is under a key that is not the session's
	kindCredentialRevoked = "CREDENTIAL_REVOKED"         // the signing key is absent from the tenant's VALID list, or the list is INVALID (record-event.v6)
	kindDelegationInvalid = "DELEGATION_INVALID"         // the token's delegation is absent, expired, bound to another key, of another principal or not covering the capability
	kindPrincipalOverride = "PRINCIPAL_OVERRIDE_ATTEMPT" // the body names an identity (A1497 item 1: the body-identity refusal)
	kindRequestIDReused   = "REQUEST_ID_REUSED"          // the request_id was used for another body (layer 1, IDEMPOTENCY_CONFLICT)
	kindProposalReplayed  = "PROPOSAL_REPLAYED"          // a recorded signature arrived again on another request (A1518)
)

// SecurityEvent is one refusal after a valid agent session, as its SECURITY_EVENT records it. PrincipalKind is the session's principal kind in the core's
// vocabulary; At is the gateway's time of the refusal (the clock interface, INV-21), which the per-agent window counts back from.
type SecurityEvent struct {
	TenantID      string
	CorrelationID string
	PrincipalKind string
	PrincipalID   string
	AgentID       string
	Kind          string
	At            time.Time
}

// SecurityEvents records the SECURITY_EVENT of a refusal (RecordJournal). ErrSecurityEventsLimited says the agent's events reached their limit and none was
// appended.
type SecurityEvents interface {
	Refused(ctx context.Context, e SecurityEvent) error
}

// ErrSecurityEventsLimited is the per-agent limit: the event was not appended. The refusal it was for stands unchanged. errNotASecurityEvent is an event the
// contract cannot hold (a kind it does not list, or no principal or agent); nothing is appended for it.
var (
	ErrSecurityEventsLimited = errors.New("proposalgateway: the agent's SECURITY_EVENTs reached the configured limit in the window; this one was not appended")
	errNotASecurityEvent     = errors.New("proposalgateway: not a SECURITY_EVENT the contract holds")
)

// The two classes of an agent's SECURITY_EVENTs, each counted against the configured limit apart, under its own lock (A1683: a stolen token cannot exhaust an
// agent's event budget). The unsigned class is a refusal before the agent's signing key is shown to have signed the request: anyone holding the session
// token can cause one. The signed class is a refusal of a request the agent's key signed (verify checks the signature before the delegation, the body, the
// scope and the receipt), which a stolen token alone cannot cause. So an attacker with the token fills the unsigned class only, and the agent's own refusals
// keep their room.
var (
	unsignedKinds = []string{kindSignatureInvalid, kindCredentialRevoked}
	signedKinds   = []string{kindDelegationInvalid, kindPrincipalOverride, kindRequestIDReused, kindProposalReplayed}
)

// securityClass is the lock key and the kinds counted with kind: the unsigned class, or the signed class for any other kind (the safer reading for a kind
// neither lists: Refused takes only the kinds securityEvent builds).
func securityClass(tenantID, agentID, kind string) (string, []string) {
	if slices.Contains(unsignedKinds, kind) {
		return "agent-security-unsigned|" + tenantID + "|" + agentID, unsignedKinds
	}
	return "agent-security|" + tenantID + "|" + agentID, signedKinds
}

// kindOfReceipt is the SecurityKind of a Journal refusal, or "" for one no kind covers: a key in flight, the agent's rate, the denial throttle, missing limits and
// a Record failure ([OPEN] P7b-1, P7b-3).
func kindOfReceipt(err error) string {
	switch {
	case errors.Is(err, ErrConflict):
		return kindRequestIDReused
	case errors.Is(err, ErrReplayed):
		return kindProposalReplayed
	}
	return ""
}

// securityEvent is the Record event of e. The three kinds only record-event.v6 lists are written at major 6, whose actor spells the end user's kind as the core
// does; every other kind at the version the contract table gives SECURITY_EVENT, with the actor as that version stores it (A1072, chain.StoredKind), as
// Execution writes CREDENTIAL_REVOKED (BEN-39 P4). A kind the contract does not list is refused: none is invented.
func securityEvent(e SecurityEvent) (chain.Event, error) {
	if !slices.Contains(chain.SecurityKindsV6(), e.Kind) {
		return chain.Event{}, fmt.Errorf("%w: %q is not a SecurityKind of record-event.v6", errNotASecurityEvent, e.Kind)
	}
	if e.PrincipalKind == "" || e.PrincipalID == "" || e.AgentID == "" {
		return chain.Event{}, fmt.Errorf("%w: it needs the session's principal and agent", errNotASecurityEvent)
	}
	version, listed := contracts.EventMinor(eventSecurity)
	if !listed {
		return chain.Event{}, errors.New("proposalgateway: SECURITY_EVENT has no version in the contract table")
	}
	kind := chain.StoredKind(e.PrincipalKind)
	if !slices.Contains(chain.SecurityKinds(), e.Kind) {
		version, kind = chain.SchemaVersionV6, e.PrincipalKind
	}
	return chain.Event{TenantID: e.TenantID, CorrelationID: e.CorrelationID, WrittenBy: emitter, Actor: kind + ":" + e.PrincipalID, EventType: eventSecurity,
		Kind: e.Kind, ObjectRef: e.AgentID, SchemaVersion: version, Payload: map[string]any{}}, nil
}

// Refused appends the SECURITY_EVENT of one refusal, in one transaction: it holds the agent's lock to the commit, counts the agent's SECURITY_EVENTs in the
// window and appends only below the limit (ErrSecurityEventsLimited otherwise). Without valid Limits, a time or a kind the contract lists, nothing is appended.
func (j *RecordJournal) Refused(ctx context.Context, e SecurityEvent) error {
	if j == nil {
		return ErrLimitsNotSet
	}
	if err := j.Limits.Valid(); err != nil {
		return err
	}
	if e.At.IsZero() {
		return errNoReceiptTime
	}
	ev, err := securityEvent(e)
	if err != nil {
		return err
	}
	ap, rp, err := j.usable(e.TenantID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	tx, err := ap.Begin(ctx)
	if err != nil {
		return fmt.Errorf("proposalgateway: begin: %w", err)
	}
	defer func() {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), j.Timeout)
		defer stop()
		_ = tx.Rollback(rb) // a no-op after a commit
	}()
	if err := j.underSecurityLimit(ctx, tx, rp, e); err != nil {
		return err
	}
	if _, err := j.Appender.Append(ctx, tx, ev); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("proposalgateway: commit: %w", err)
	}
	return nil
}

// underSecurityLimit holds the lock of the agent's class of e to the commit and refuses when the agent's SECURITY_EVENTs of that class recorded in the window
// have reached the limit. The lock waits, within the journal's timeout, so two refusals of one agent and class are counted one after the other and cannot both
// read the count below the limit.
func (j *RecordJournal) underSecurityLimit(ctx context.Context, tx pgx.Tx, rp *pgxpool.Pool, e SecurityEvent) error {
	lock, kinds := securityClass(e.TenantID, e.AgentID, e.Kind)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lock); err != nil {
		return fmt.Errorf("proposalgateway: the agent's lock: %w", err)
	}
	var n int
	if err := rp.QueryRow(ctx, `SELECT count(*) FROM record_read_chain_t()
		WHERE event_type = $1 AND object_ref = $2 AND ((body::jsonb)->>'at')::timestamptz > $3 AND (body::jsonb)->>'kind' = ANY($4)`,
		eventSecurity, e.AgentID, j.Limits.securitySince(e.At), kinds).Scan(&n); err != nil {
		return fmt.Errorf("proposalgateway: count the agent's SECURITY_EVENTs: %w", err)
	}
	if j.Limits.securityOver(n) {
		return ErrSecurityEventsLimited
	}
	return nil
}

// audit records the SECURITY_EVENT of a refusal of kind ("" records nothing) for the session's agent. It never changes the refusal: a suppressed event and one the
// Record could not take are logged with the correlation and the kind only (AGENT-13), and the caller answers the refusal it already had.
func (g *Gateway) audit(ctx context.Context, tenantID, principalKind, principalID, agentID, correlationID, kind string) {
	if kind == "" {
		return
	}
	err := g.c.Audit.Refused(ctx, SecurityEvent{TenantID: tenantID, CorrelationID: correlationID, PrincipalKind: principalKind, PrincipalID: principalID,
		AgentID: agentID, Kind: kind, At: g.c.Now().UTC()})
	switch {
	case errors.Is(err, ErrSecurityEventsLimited):
		slog.Info("agent security event suppressed by the per-agent limit", "correlation_id", correlationID, "kind", kind)
	case err != nil:
		slog.Warn("agent security event not recorded", "correlation_id", correlationID, "kind", kind)
	}
}
