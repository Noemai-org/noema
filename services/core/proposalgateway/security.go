package proposalgateway

// BEN-39 P6 and P7b (A1679 on noema#1588, SR B1, B3; A1518; A1510 items 2 and 5; A1497 item 1 as A1510 narrows it; A1683; A1490 D3 and its fifth amendment;
// record-event.v6 SecurityKind; EC-E16, INV-12, INV-21, INV-30, AGENT-13, AGENT-16; REQ-SEC-001, REQ-SEC-003, REQ-AUD-001): the Record side of a refusal after a
// valid agent session, of a refused signature's replay, of a received proposal's admission and of the per-key hold. The Record is the only store: there is no
// table of refusals or of proposals; every read is the tenant's own chain through its record_read login.
//
// A refusal after the session appends one SECURITY_EVENT of the kind record-event.v6 gives it, before the refusal is answered; nothing is appended for a request
// refused before the session (the middleware's refusals stay out of the Record). The events are limited per agent and per class (A1510 item 2, A1683): counted
// from the Record under a per-agent, per-class lock, in the same transaction as the append, against a configured limit with no default (Limits.SecurityEvents).
// The event names the represented principal as its actor (D2), the agent as its object, the request's correlation and its kind. Its payload holds the agent's
// id, the internal code and the hash of the signature bytes (A1518: the replay key and its answer; A1518 + AGENTS §3b, BO2 merge decision; replaces P7b-3's {}),
// never a token, a key, a body or stated reasoning (AGENT-13).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The SecurityKinds of record-event.v6 the proposal path writes, and the refusal each records. A refusal that none of them covers writes no SECURITY_EVENT.
const (
	kindSignatureInvalid  = "SIGNATURE_INVALID"          // the proposal signature is absent, malformed, stale or does not verify, or is under a key that is not the session's
	kindCredentialRevoked = "CREDENTIAL_REVOKED"         // #nosec G101 -- an error code of a closed list, not a secret; the signing key is absent from the tenant's VALID list, or the list is INVALID (record-event.v6)
	kindDelegationInvalid = "DELEGATION_INVALID"         // the delegation is absent, expired, bound to another key, of another principal or not covering the capability
	kindPrincipalOverride = "PRINCIPAL_OVERRIDE_ATTEMPT" // the body names an identity (A1497 item 1: the body-identity refusal)
	kindRequestIDReused   = "REQUEST_ID_REUSED"          // the request_id was used for another body (layer 1, IDEMPOTENCY_CONFLICT)
	kindProposalReplayed  = "PROPOSAL_REPLAYED"          // a recorded signature arrived again on another request (A1518)
	kindCrossScope        = "CROSS_SCOPE_ATTEMPT"        // a status handle that is not this agent's, principal's and delegation's, or whose delegation is gone (case 31)
)

const (
	eventSecurity = "SECURITY_EVENT"
	eventAdmitted = "INTENT_ADMITTED"
	eventRejected = "INTENT_REJECTED_AT_GATE"
	holdPrefix    = "hold|" // the hold's lock is not Receive's transaction lock on the same key: the two never block each other
)

// ErrSecurityEventsLimited is the per-agent limit: the event was not appended. errNotASecurityEvent is an event the contract cannot hold (a kind it does not
// list, or no principal, agent or code); nothing is appended for it.
var (
	ErrSecurityEventsLimited = errors.New("proposalgateway: the agent's SECURITY_EVENTs reached the configured limit in the window; this one was not appended")
	errNotASecurityEvent     = errors.New("proposalgateway: not a SECURITY_EVENT the contract holds")
)

// Who a SECURITY_EVENT is counted against (A1778, keeping A1734 and A1683, with no new limit value). The unsigned kinds are refusals before the agent's
// signing key is shown to have signed the request: anyone holding the session token can cause one, so it proves nothing about the agent it names and is
// counted against no agent, only against the tenant's one unattributed budget. The signed kinds are refusals of a request the agent's key signed (verify
// checks the signature before the delegation, the body, the scope and the receipt), which a stolen token alone cannot cause; with PROPOSAL_IN_FLIGHT's
// IDEMPOTENCY_COLLISION (refused after verification, P6) they are attributed to the agent. Each budget's ceiling is the declared limit: no agent has more
// than the limit recorded against it, and a flood of forged tokens fills only the unattributed budget. The agent's rate does not count the unsigned kinds
// either (A1725).
var (
	unsignedKinds   = []string{kindSignatureInvalid, kindCredentialRevoked}
	signedKinds     = []string{kindDelegationInvalid, kindPrincipalOverride, kindRequestIDReused, kindProposalReplayed, kindCrossScope}
	attributedKinds = append(slices.Clip(signedKinds), kindInFlight)
)

// securityBudget is the lock, the kinds counted with kind and the agent the count is limited to ("" is the tenant's unattributed budget). A kind neither
// list holds is attributed to the agent: Security takes only the kinds securityEvent builds, and the agent's budget is the stricter one to fill.
func securityBudget(tenantID, agentID, kind string) (string, []string, string) {
	if slices.Contains(unsignedKinds, kind) {
		return "tenant-security-unattributed|" + tenantID, unsignedKinds, ""
	}
	return "agent-security|" + tenantID + "|" + agentID, attributedKinds, agentID
}

// sigHash is the hash of a signature's bytes as received: the replay key (A1518).
func sigHash(sig []byte) string { return crypto.Hash(sig) }

// securityEvent is the SECURITY_EVENT of one refusal. The three kinds only record-event.v6 lists are written at major 6, whose actor spells the end user's kind
// as the core does; every other kind at the version the contract table gives SECURITY_EVENT, with the actor as that version stores it (A1072, chain.StoredKind),
// as Execution writes CREDENTIAL_REVOKED. A kind the contract does not list is refused: none is invented.
func securityEvent(e SecurityEvent) (chain.Event, error) {
	if !slices.Contains(chain.SecurityKindsV6(), e.Kind) {
		return chain.Event{}, fmt.Errorf("%w: %q is not a SecurityKind of record-event.v6", errNotASecurityEvent, e.Kind)
	}
	if e.PrincipalKind == "" || e.PrincipalID == "" || e.AgentID == "" || e.Code == "" {
		return chain.Event{}, fmt.Errorf("%w: it needs the session's principal, its agent and the refusal's code", errNotASecurityEvent)
	}
	version, listed := contracts.EventMinor(eventSecurity)
	if !listed {
		return chain.Event{}, errors.New("proposalgateway: SECURITY_EVENT has no version in the contract table")
	}
	kind := chain.StoredKind(e.PrincipalKind)
	if !slices.Contains(chain.SecurityKinds(), e.Kind) {
		version, kind = chain.SchemaVersionV6, e.PrincipalKind
	}
	payload := map[string]any{"agent_id": e.AgentID, "reason_code": e.Code}
	if e.SignatureSHA256 != "" {
		payload["signature_sha256"] = e.SignatureSHA256
	}
	return chain.Event{TenantID: e.TenantID, CorrelationID: e.CorrelationID, WrittenBy: emitter, Actor: kind + ":" + e.PrincipalID, EventType: eventSecurity,
		Kind: e.Kind, ObjectRef: e.AgentID, SchemaVersion: version, Payload: payload}, nil
}

// Security appends the SECURITY_EVENT of one refusal, before the refusal is answered, in one transaction: it holds the lock of the agent's class to the commit,
// counts the agent's SECURITY_EVENTs of that class in the window and appends only below the limit (ErrSecurityEventsLimited otherwise). Without valid Limits, a
// time or an event the contract holds, nothing is appended.
func (j *RecordJournal) Security(ctx context.Context, e SecurityEvent) error {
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
	return j.securityOn(ctx, ap, rp, e, ev)
}

// securityOn appends one SECURITY_EVENT in its own transaction, begun on b, under the per-agent limit of its class (underSecurityLimit), which reads through the
// tenant's read pool rp, never a second connection of b's pool (A1727).
func (j *RecordJournal) securityOn(ctx context.Context, b txBeginner, rp *pgxpool.Pool, e SecurityEvent, ev chain.Event) error {
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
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
	lock, kinds, agent := securityBudget(e.TenantID, e.AgentID, e.Kind)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lock); err != nil {
		return fmt.Errorf("proposalgateway: the agent's lock: %w", err)
	}
	n, err := j.countClass(ctx, rp, agent, e.At, kinds)
	if err != nil {
		return err
	}
	if j.Limits.securityOver(n) {
		return ErrSecurityEventsLimited
	}
	return nil
}

// countClass counts the SECURITY_EVENTs of kinds recorded in the window counted back from at: the agent's, or with agentID "" the tenant's whichever agent
// they name (the read is the login's tenant's chain, 0004).
func (j *RecordJournal) countClass(ctx context.Context, rp *pgxpool.Pool, agentID string, at time.Time, kinds []string) (int, error) {
	var n int
	if err := rp.QueryRow(ctx, `SELECT count(*) FROM record_read_chain_t()
		WHERE event_type = $1 AND ($2 = '' OR object_ref = $2) AND ((body::jsonb)->>'at')::timestamptz > $3 AND (body::jsonb)->>'kind' = ANY($4)`,
		eventSecurity, agentID, j.Limits.securitySince(at), kinds).Scan(&n); err != nil {
		return 0, fmt.Errorf("proposalgateway: count the agent's SECURITY_EVENTs: %w", err)
	}
	return n, nil
}

// SecurityLimited reads, without a lock, whether the agent's signed class of SECURITY_EVENTs in the window counted back from at has reached the limit (BO2 merge
// decision 4). Without valid Limits or a time it answers an error, never "not limited".
func (j *RecordJournal) SecurityLimited(ctx context.Context, tenantID, agentID string, at time.Time) (bool, error) {
	if j == nil {
		return false, ErrLimitsNotSet
	}
	if err := j.Limits.Valid(); err != nil {
		return false, err
	}
	if at.IsZero() {
		return false, errNoReceiptTime
	}
	_, rp, err := j.usable(tenantID)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	n, err := j.countClass(ctx, rp, agentID, at, attributedKinds)
	if err != nil {
		return false, err
	}
	return j.Limits.securityOver(n), nil
}

// RefusedSignature answers the code the edge recorded for the first refusal of this signature in the tenant's chain, if there is one (A1518).
func (j *RecordJournal) RefusedSignature(ctx context.Context, tenantID, signatureSHA256 string) (string, bool, error) {
	_, rp, err := j.usable(tenantID)
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	var payload string
	err = rp.QueryRow(ctx, `SELECT payload::text FROM record_read_chain_t()
		WHERE event_type = $1 AND written_by = $2 AND (payload::jsonb)->>'signature_sha256' = $3 ORDER BY seq LIMIT 1`, eventSecurity, emitter, signatureSHA256).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("proposalgateway: read the Record: %w", err)
	}
	var p struct {
		Code string `json:"reason_code"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil || p.Code == "" {
		return "", false, errors.New("proposalgateway: a recorded refusal cannot be read")
	}
	return p.Code, true, nil
}

// Progress reads a received proposal's admission from its correlation: the first INTENT_ADMITTED (its intent at its version) or the gate's recorded reason codes.
func (j *RecordJournal) Progress(ctx context.Context, tenantID, correlationID string) (Progress, error) {
	_, rp, err := j.usable(tenantID)
	if err != nil {
		return Progress{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	rows, err := rp.Query(ctx, `SELECT event_type, payload::text FROM record_read_chain_t()
		WHERE correlation_id = $1 AND event_type IN ($2, $3) ORDER BY seq`, correlationID, eventAdmitted, eventRejected)
	if err != nil {
		return Progress{}, fmt.Errorf("proposalgateway: read the Record: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var eventType, payload string
		if err := rows.Scan(&eventType, &payload); err != nil {
			return Progress{}, fmt.Errorf("proposalgateway: read the Record: %w", err)
		}
		return progressOf(eventType, payload)
	}
	return Progress{}, rows.Err()
}

// progressOf reads the first admission event of a proposal.
func progressOf(eventType, payload string) (Progress, error) {
	var p struct {
		IntentID string   `json:"intent_id"`
		Version  int      `json:"version"`
		Codes    []string `json:"reason_codes"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return Progress{}, errors.New("proposalgateway: an admission event cannot be read")
	}
	if eventType == eventRejected {
		if len(p.Codes) == 0 {
			return Progress{}, errors.New("proposalgateway: a gate refusal without codes")
		}
		return Progress{Rejected: p.Codes}, nil
	}
	if p.IntentID == "" || p.Version < 1 {
		return Progress{}, errors.New("proposalgateway: an admission without its intent")
	}
	return Progress{IntentRef: fmt.Sprintf("%s@%d", p.IntentID, p.Version)}, nil
}

// Hold takes a session-scoped advisory lock on the key, on one connection of the tenant's core-edge login kept for the request, without waiting: another
// request holding it is ErrInFlight. The receipt and every refusal recorded under the hold are written on that same connection (A1727): a held request never
// asks the pool for a second one, so N holders on a pool of N connections never wait on each other. Release unlocks it; if the unlock cannot be confirmed the
// connection is closed, which ends its session and its lock.
func (j *RecordJournal) Hold(ctx context.Context, tenantID, key string) (Held, error) {
	ap, rp, err := j.usable(tenantID)
	if err != nil {
		return nil, err
	}
	conn, release, err := holdOn(ctx, ap, holdPrefix+key, j.Timeout)
	if err != nil {
		return nil, err
	}
	return &heldConn{j: j, tenant: tenantID, conn: conn, rp: rp, release: release}, nil
}

// heldConn is a hold and the connection that keeps it. Its writes are for its own tenant only (INV-12), and none is made after Release.
type heldConn struct {
	j       *RecordJournal
	tenant  string
	conn    *pgxpool.Conn
	rp      *pgxpool.Pool
	release func()
	mu      sync.Mutex
	done    bool
}

var errHoldReleased = errors.New("proposalgateway: the hold is released")

// use runs f on the hold's connection, one write at a time: a pgx connection serves one caller.
func (h *heldConn) use(tenant string, f func(b txBeginner) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.done {
		return errHoldReleased
	}
	if tenant != h.tenant {
		return errors.New("proposalgateway: a write for another tenant under this hold")
	}
	return f(h.conn)
}

func (h *heldConn) Receive(ctx context.Context, r Received) (Receipt, error) {
	var got Receipt
	err := h.use(r.TenantID, func(b txBeginner) error {
		var err error
		got, err = h.j.receiveOn(ctx, b, h.rp, r)
		return err
	})
	return got, err
}

func (h *heldConn) Security(ctx context.Context, e SecurityEvent) error {
	if e.At.IsZero() {
		return errNoReceiptTime
	}
	ev, err := securityEvent(e)
	if err != nil {
		return err
	}
	return h.use(e.TenantID, func(b txBeginner) error { return h.j.securityOn(ctx, b, h.rp, e, ev) })
}

func (h *heldConn) Release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.done {
		h.done = true
		h.release()
	}
}

func holdOn(ctx context.Context, ap *pgxpool.Pool, key string, timeout time.Duration) (*pgxpool.Conn, func(), error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := ap.Acquire(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("proposalgateway: hold: %w", err)
	}
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, key).Scan(&locked); err != nil {
		closeConn(conn, timeout)
		return nil, nil, fmt.Errorf("proposalgateway: hold: %w", err)
	}
	if !locked {
		conn.Release()
		return nil, nil, ErrInFlight
	}
	var once sync.Once
	return conn, func() {
		once.Do(func() {
			uctx, stop := context.WithTimeout(context.Background(), timeout)
			defer stop()
			var unlocked bool
			if err := conn.QueryRow(uctx, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, key).Scan(&unlocked); err != nil || !unlocked {
				closeConn(conn, timeout)
				return
			}
			conn.Release()
		})
	}, nil
}

// closeConn takes the connection out of the pool and closes it: its session ends, and every advisory lock it held with it.
func closeConn(conn *pgxpool.Conn, timeout time.Duration) {
	ctx, stop := context.WithTimeout(context.Background(), timeout)
	defer stop()
	_ = conn.Hijack().Close(ctx)
}
