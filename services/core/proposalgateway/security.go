package proposalgateway

// BEN-39 P6, A1679 on noema#1588 (SR B1, B3; A1518; A1490 D3 and its fifth amendment; EC-E16, INV-30): the Record side of a refusal after a valid agent session,
// of a refused signature's replay, of a received proposal's admission and of the per-key hold. The Record is the only store: there is no table of refusals or
// of proposals; every read is the tenant's own chain through its record_read login.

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

// The SecurityKinds of record-event.v6 the proposal path writes, and the refusal each records (the names P7b gives them, A1683).
const (
	kindSignatureInvalid  = "SIGNATURE_INVALID"   // the proposal signature is absent, malformed, stale or does not verify, or is under a key that is not the session's
	kindCredentialRevoked = "CREDENTIAL_REVOKED"  // the signing key is absent from the tenant's VALID list, or the list is INVALID
	kindDelegationInvalid = "DELEGATION_INVALID"  // the delegation is absent, expired, bound to another key, of another principal or not covering the capability
	kindRequestIDReused   = "REQUEST_ID_REUSED"   // the request_id was used for another body (layer 1, IDEMPOTENCY_CONFLICT)
	kindProposalReplayed  = "PROPOSAL_REPLAYED"   // a recorded signature arrived again on another request (A1518)
	kindCrossScope        = "CROSS_SCOPE_ATTEMPT" // a status handle that is not this agent's, principal's and delegation's, or whose delegation is gone (case 31)
)

// unsignedKinds are the refusals before the agent's signing key is shown to have signed the request: anyone holding the session token can cause one (A1683).
// The agent's rate does not count them (A1725).
var unsignedKinds = []string{kindSignatureInvalid, kindCredentialRevoked}

const (
	eventSecurity = "SECURITY_EVENT"
	eventAdmitted = "INTENT_ADMITTED"
	eventRejected = "INTENT_REJECTED_AT_GATE"
	holdPrefix    = "hold|" // the hold's lock is not Receive's transaction lock on the same key: the two never block each other
)

// sigHash is the hash of a signature's bytes as received: the replay key (A1518).
func sigHash(sig []byte) string { return crypto.Hash(sig) }

// securityEvent is the SECURITY_EVENT of one refusal. The three kinds only record-event.v6 lists are written at major 6, whose actor spells the end user's kind
// as the core does; every other kind at the version the contract table gives SECURITY_EVENT, with the actor as that version stores it (A1072, chain.StoredKind),
// as P7b and Execution write it. A kind the contract does not list is refused: none is invented. The payload holds ids, the hash of the signature bytes and the
// internal code (A1518: the replay key and its answer), never a token, a key or a body (AGENT-13).
func securityEvent(e SecurityEvent) (chain.Event, error) {
	if !slices.Contains(chain.SecurityKindsV6(), e.Kind) {
		return chain.Event{}, fmt.Errorf("proposalgateway: %q is not a SecurityKind of record-event.v6", e.Kind)
	}
	if e.PrincipalKind == "" || e.PrincipalID == "" || e.AgentID == "" || e.Code == "" {
		return chain.Event{}, errors.New("proposalgateway: a SECURITY_EVENT needs the session's principal, its agent and the refusal's code")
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

// Security appends one refusal's SECURITY_EVENT in its own transaction, before the refusal is answered.
func (j *RecordJournal) Security(ctx context.Context, e SecurityEvent) error {
	ev, err := securityEvent(e)
	if err != nil {
		return err
	}
	ap, _, err := j.usable(e.TenantID)
	if err != nil {
		return err
	}
	return j.securityOn(ctx, ap, ev)
}

// securityOn appends one SECURITY_EVENT in its own transaction, begun on b.
func (j *RecordJournal) securityOn(ctx context.Context, b txBeginner, ev chain.Event) error {
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("proposalgateway: begin: %w", err)
	}
	if _, err := j.Appender.Append(ctx, tx, ev); err != nil {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), j.Timeout)
		defer stop()
		_ = tx.Rollback(rb)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("proposalgateway: commit: %w", err)
	}
	return nil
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
	ev, err := securityEvent(e)
	if err != nil {
		return err
	}
	return h.use(e.TenantID, func(b txBeginner) error { return h.j.securityOn(ctx, b, ev) })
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
