package proposalgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	emitter           = "core-edge" // the edge writes the Record-first event of a proposal, as it writes INPUT_RECEIVED
	eventReceived     = "PROPOSAL_RECEIVED"
	eventDeduplicated = "PROPOSAL_DEDUPLICATED"
	eventDecision     = "DECISION_MADE"           // Trust's decision; a REJECT on the proposal's correlation is a refusal (BEN-39 P7)
	eventGateRefusal  = "INTENT_REJECTED_AT_GATE" // the builder's or the gate's refusal of the proposal (admit.go)
	eventInput        = "INPUT_RECEIVED"          // a Mode 1 request's first event: a gate refusal on its correlation is not the agent's (A1725)
)

// RecordJournal is the Journal on the Record, the only store (INV-30): there is no table of proposals. Append is the tenant's core-edge login; Read is
// the tenant's record_read login, which reads the tenant's own chain through record_read_chain_t, as the input gateway's index does.
//
// Layer 1 is atomic per key: Receive holds a transaction-scoped advisory lock on (tenant, principal, agent, request_id) in the append transaction while it
// reads and appends. A second request with the same key while the first is being admitted does not wait: it is ErrInFlight, retryable (case 11). The
// lookup has no time window: a request_id once used by this agent for this principal names that proposal for as long as the Record holds it (the safer
// reading; the deduplication window is a Founder value, A1490 D16, not stated here).
//
// The agent-edge limits (BEN-39 P7, limits.go) are read from the Record in the same transaction, in this order: the agent's rate first, under a per-agent advisory
// lock held to the commit, so a burst cannot pass the count together (a repeat counts, case 33); then layer 1, so a repeat is answered with its original, never
// throttled; then the replay check; then the denial throttle on the principal and the target (case 32), under a lock of the tenant, the principal and the target held to the
// commit, counting undecided proposals as possible refusals (A1675). A refusal appends nothing. Without valid Limits every
// receipt is refused (fail closed); Find, a status read, does not need them.
type RecordJournal struct {
	Append   map[string]*pgxpool.Pool
	Read     map[string]*pgxpool.Pool
	Appender *chain.Appender
	Timeout  time.Duration
	Limits   Limits
}

type prior struct {
	eventID, correlationID string
	payload                contracts.RecordEventV6ProposalReceivedPayload
}

func (j *RecordJournal) usable(tenant string) (*pgxpool.Pool, *pgxpool.Pool, error) {
	if j == nil || j.Appender == nil || j.Timeout <= 0 {
		return nil, nil, errors.New("proposalgateway: the journal needs an appender and a positive timeout")
	}
	a, r := j.Append[tenant], j.Read[tenant]
	if a == nil || r == nil {
		return nil, nil, errors.New("proposalgateway: no Record login for the tenant")
	}
	return a, r, nil
}

// txBeginner is where a Record write's transaction begins: the tenant's core-edge pool, or the one connection a hold keeps (A1727).
type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Receive appends PROPOSAL_RECEIVED for a new proposal, or PROPOSAL_DEDUPLICATED for a repeat with the same key and body, in one transaction on a connection
// of the tenant's core-edge pool. The gateway receives under a hold, on the hold's own connection (Held.Receive).
func (j *RecordJournal) Receive(ctx context.Context, r Received) (Receipt, error) {
	if j == nil {
		return Receipt{}, ErrLimitsNotSet
	}
	if err := j.Limits.Valid(); err != nil {
		return Receipt{}, err
	}
	if r.At.IsZero() {
		return Receipt{}, errNoReceiptTime
	}
	ap, rp, err := j.usable(r.TenantID)
	if err != nil {
		return Receipt{}, err
	}
	return j.receiveOn(ctx, ap, rp, r)
}

// receiveOn is Receive with its transaction begun on b.
func (j *RecordJournal) receiveOn(ctx context.Context, b txBeginner, rp *pgxpool.Pool, r Received) (Receipt, error) {
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return Receipt{}, fmt.Errorf("proposalgateway: begin: %w", err)
	}
	defer func() {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), j.Timeout)
		defer stop()
		_ = tx.Rollback(rb) // a no-op after a commit
	}()
	key := r.TenantID + "|" + r.PrincipalID + "|" + string(r.Payload.AgentId) + "|" + string(r.Payload.RequestId)
	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))`, key).Scan(&locked); err != nil {
		return Receipt{}, fmt.Errorf("proposalgateway: lock: %w", err)
	}
	if !locked {
		return Receipt{}, ErrInFlight
	}
	if err := j.underAgentRate(ctx, tx, rp, r); err != nil {
		return Receipt{}, err
	}
	earlier, err := j.find(ctx, rp, r.Actor, `(payload::jsonb)->>'agent_id' = $3 AND (payload::jsonb)->>'request_id' = $4`, string(r.Payload.AgentId), string(r.Payload.RequestId))
	if err != nil {
		return Receipt{}, err
	}
	if len(earlier) > 0 {
		o := earlier[0]
		if o.payload.BodySha256 != r.Payload.BodySha256 {
			return Receipt{}, ErrConflict
		}
		ev := chain.Event{TenantID: r.TenantID, CorrelationID: o.correlationID, WrittenBy: emitter, Actor: r.Actor, EventType: eventDeduplicated,
			ObjectRef: string(o.payload.ProposalId),
			Payload: contracts.RecordEventV6ProposalDeduplicatedPayload{ProposalId: o.payload.ProposalId, RequestId: o.payload.RequestId,
				AgentId: o.payload.AgentId, OriginalEventId: contracts.CommonV3RecordEventId(o.eventID), BodySha256: o.payload.BodySha256}}
		if _, err := j.Appender.Append(ctx, tx, ev); err != nil {
			return Receipt{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Receipt{}, fmt.Errorf("proposalgateway: commit: %w", err)
		}
		return Receipt{ProposalID: string(o.payload.ProposalId), CorrelationID: o.correlationID, EventID: o.eventID, Deduplicated: true,
			DelegationRef: string(o.payload.DelegationRef)}, nil
	}
	replayed, err := j.find(ctx, rp, "", `(payload::jsonb)->>'signature_sha256' = $3 AND $4 = $4`, string(r.Payload.SignatureSha256), "")
	if err != nil {
		return Receipt{}, err
	}
	if len(replayed) > 0 {
		return Receipt{}, ErrReplayed
	}
	if err := j.underDenialThrottle(ctx, tx, rp, r); err != nil {
		return Receipt{}, err
	}
	st, err := j.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: r.Actor,
		EventType: eventReceived, ObjectRef: string(r.Payload.ProposalId), Payload: r.Payload})
	if err != nil {
		return Receipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Receipt{}, fmt.Errorf("proposalgateway: commit: %w", err)
	}
	return Receipt{ProposalID: string(r.Payload.ProposalId), CorrelationID: r.CorrelationID, EventID: st.EventID, DelegationRef: string(r.Payload.DelegationRef)}, nil
}

// underAgentRate holds the agent's lock to the commit and refuses the receipt when the agent's requests recorded in its window (agentCount) have reached its rate.
// The lock waits, within the journal's timeout: the agent's receipts are counted one after another, so two cannot both read the count below the rate.
func (j *RecordJournal) underAgentRate(ctx context.Context, tx pgx.Tx, rp *pgxpool.Pool, r Received) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "agent-rate|"+r.TenantID+"|"+string(r.Payload.AgentId)); err != nil {
		return fmt.Errorf("proposalgateway: the agent's lock: %w", err)
	}
	kind, id, _ := strings.Cut(r.Actor, ":")
	return j.agentRate(ctx, rp, string(r.Payload.AgentId), chain.StoredKind(kind)+":"+id, r.At)
}

// AgentRate is the agent's rate asked first, after a valid agent session and before anything of the request is read or appended (A1725): ErrRateLimited when
// the agent's requests recorded in its window have reached the limit. It takes no lock: the receipt counts again under the agent's lock (underAgentRate). Without
// valid Limits or a time it is an error, never "below the limit".
func (j *RecordJournal) AgentRate(ctx context.Context, tenantID, agentID, actor string, at time.Time) error {
	if j == nil {
		return ErrLimitsNotSet
	}
	if err := j.Limits.Valid(); err != nil {
		return err
	}
	if at.IsZero() {
		return errNoReceiptTime
	}
	_, rp, err := j.usable(tenantID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	return j.agentRate(ctx, rp, agentID, actor, at)
}

// agentCountSQL counts what one agent's requests appended in the window (A1725, case 33): each PROPOSAL_RECEIVED and PROPOSAL_DEDUPLICATED of the agent (a repeat
// counts), and each other request of it that reached settle: a correlation that holds a SECURITY_EVENT the edge wrote for the agent in the signed class, or a
// gate refusal of the represented principal on a correlation that holds no receipt and no Mode 1 input (a body that failed the contract on the agent route; the
// gate's refusal names no agent, so it is the principal's, across its agents: the stricter reading). A refusal of the unsigned class is not counted, so a stolen
// token alone cannot use up the agent's rate (A1683). $1 and $2 are the receipt types, $3 the agent, $4 the window's start, $5 SECURITY_EVENT, $6 the edge,
// $7 the unsigned kinds, $8 the gate refusal, $9 the principal as the gate's refusal stores it, $10 the Mode 1 input.
const agentCountSQL = `WITH c AS (SELECT correlation_id, event_type, actor, object_ref, written_by, (body::jsonb)->>'kind' AS kind, payload::jsonb AS p,
		((body::jsonb)->>'at')::timestamptz AS at FROM record_read_chain_t())
	SELECT (SELECT count(*) FROM c WHERE c.event_type IN ($1, $2) AND c.p->>'agent_id' = $3 AND c.at > $4)
		+ (SELECT count(DISTINCT r.correlation_id) FROM c r WHERE r.at > $4 AND (
			(r.event_type = $5 AND r.written_by = $6 AND r.object_ref = $3 AND NOT (r.kind = ANY($7)))
			OR (r.event_type = $8 AND r.actor = $9 AND NOT EXISTS (SELECT 1 FROM c d WHERE d.correlation_id = r.correlation_id AND d.event_type IN ($1, $10)))))`

// agentRate counts the agent's requests in the window counted back from at (agentCountSQL) and refuses at the limit.
func (j *RecordJournal) agentRate(ctx context.Context, rp *pgxpool.Pool, agentID, actor string, at time.Time) error {
	var n int
	if err := rp.QueryRow(ctx, agentCountSQL, eventReceived, eventDeduplicated, agentID, j.Limits.agentSince(at), eventSecurity, emitter, unsignedKinds,
		eventGateRefusal, actor, eventInput).Scan(&n); err != nil {
		return fmt.Errorf("proposalgateway: count the agent's requests: %w", err)
	}
	if j.Limits.agentOver(n) {
		return ErrRateLimited
	}
	return nil
}

// underDenialThrottle refuses a new proposal when the principal's proposals for the same target, from any of its agents, were refused, or are not yet decided, that many
// times in the window (A1675: the limit is hard). It first takes, in the receipt's transaction tx, the advisory lock of the tenant, the principal and the target, held to the
// commit, so the principal's receipts on one target are counted one after another. A refusal is a received proposal whose correlation holds a REJECT decision or a gate
// refusal; an undecided one holds neither a decision nor a gate refusal and counts as a refusal it may become, so racing agents cannot pass the limit together. Another
// principal's, another target's, an ALLOW (or any other decision) and an older proposal do not count. The target is the reference the proposal names, as received.
func (j *RecordJournal) underDenialThrottle(ctx context.Context, tx pgx.Tx, rp *pgxpool.Pool, r Received) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, throttleLockName(r)); err != nil {
		return fmt.Errorf("proposalgateway: the throttle's lock: %w", err)
	}
	var n int
	if err := rp.QueryRow(ctx, `WITH c AS (SELECT correlation_id, actor, event_type, payload::jsonb AS p, ((body::jsonb)->>'at')::timestamptz AS at FROM record_read_chain_t())
		SELECT count(*) FROM c r WHERE r.event_type = $1 AND r.actor = $2 AND r.p->>'target_ref' = $3 AND r.at > $4
		AND (EXISTS (SELECT 1 FROM c d WHERE d.correlation_id = r.correlation_id AND (d.event_type = $5 OR (d.event_type = $6 AND d.p->>'decision_outcome' = 'REJECT')))
		OR NOT EXISTS (SELECT 1 FROM c d WHERE d.correlation_id = r.correlation_id AND d.event_type IN ($5, $6)))`,
		eventReceived, r.Actor, string(r.Payload.TargetRef), j.Limits.denialSince(r.At), eventGateRefusal, eventDecision).Scan(&n); err != nil {
		return fmt.Errorf("proposalgateway: count the refusals on the target: %w", err)
	}
	if j.Limits.targetOver(n) {
		return ErrThrottled
	}
	return nil
}

// throttleLockName is the key of the transaction-scoped advisory lock of one principal's denial throttle on one target in one tenant (A1675): the principal is the Record
// actor the throttle counts. The target is last, so the key is unambiguous.
func throttleLockName(r Received) string {
	return "target-denials|" + r.TenantID + "|" + r.Actor + "|" + string(r.Payload.TargetRef)
}

// Find reads the received event of proposalID for exactly this principal and agent in the tenant's own chain; anything else is ErrNotFound.
func (j *RecordJournal) Find(ctx context.Context, tenantID, principalID, agentID, proposalID string) (Receipt, error) {
	_, rp, err := j.usable(tenantID)
	if err != nil {
		return Receipt{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	got, err := j.find(ctx, rp, "", `(payload::jsonb)->>'proposal_id' = $3 AND (payload::jsonb)->>'agent_id' = $4`, proposalID, agentID)
	if err != nil {
		return Receipt{}, err
	}
	for _, p := range got {
		if actorPrincipal(p.actor) == principalID {
			return Receipt{ProposalID: proposalID, CorrelationID: p.correlationID, EventID: p.eventID, DelegationRef: string(p.payload.DelegationRef)}, nil
		}
	}
	return Receipt{}, ErrNotFound
}

type found struct {
	prior
	actor string
}

// find reads the tenant's PROPOSAL_RECEIVED events matching where ($3 and $4 are its arguments), newest first; actor, when set, must match too.
func (j *RecordJournal) find(ctx context.Context, rp *pgxpool.Pool, actor, where, a3, a4 string) ([]found, error) {
	rows, err := rp.Query(ctx, `SELECT event_id, correlation_id, actor, payload::text FROM record_read_chain_t()
		WHERE event_type = $1 AND ($2 = '' OR actor = $2) AND `+where+` ORDER BY seq DESC`, eventReceived, actor, a3, a4)
	if err != nil {
		return nil, fmt.Errorf("proposalgateway: read the Record: %w", err)
	}
	defer rows.Close()
	var out []found
	for rows.Next() {
		var f found
		var payload string
		if err := rows.Scan(&f.eventID, &f.correlationID, &f.actor, &payload); err != nil {
			return nil, fmt.Errorf("proposalgateway: read the Record: %w", err)
		}
		if err := json.Unmarshal([]byte(payload), &f.payload); err != nil {
			return nil, fmt.Errorf("proposalgateway: a received event cannot be read: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// actorPrincipal is the id of a "<kind>:<id>" actor.
func actorPrincipal(actor string) string {
	for i := len(actor) - 1; i >= 0; i-- {
		if actor[i] == ':' {
			return actor[i+1:]
		}
	}
	return ""
}
