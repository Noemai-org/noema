package ledger

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// pgDispatchBudget is the SQLSTATE of migration 0023: the key's dispatch budget is spent, or the event's key cannot be read.
const pgDispatchBudget = "NS002"

const (
	eventGrantSpent        = "GRANT_SPENT"
	eventDispatchAttempted = "DISPATCH_ATTEMPTED"
	eventSlotDispatched    = "EFFECT_SLOT_DISPATCHED"
	eventSecurity          = "SECURITY_EVENT"
	kindCollision          = "IDEMPOTENCY_COLLISION"
)

// Spend is E8 (PERD 27.1): in one SERIALIZABLE transaction, check the grant is still unspent, read the kill switch,
// upsert the idempotency record (DISPATCHING, attempt + 1), insert grant_spend (unique grant ID and nonce), mark
// the grant SPENT and append GRANT_SPENT and DISPATCH_ATTEMPTED. All or nothing: if any step fails, nothing is
// dispatched. A grant that was already spent or voided, or that loses a race to a concurrent spend, is a Replay. The spends of one tenant take turns on that tenant's
// advisory lock (withSpendLock), so they do not race each other on the Record chain head. A transaction the database still refuses with a serialization failure is run
// again as a fresh transaction, up to SerializationAttempts attempts in all (spendWithRetry); after the last, the error is controller.ErrSpendRetryable around the
// database's own: nothing was spent and the grant is still ISSUED.
func (l *Ledger) Spend(ctx context.Context, cmd controller.SpendCommand) (controller.SpendResult, error) {
	res, err := l.spendOnce(ctx, cmd)
	settleKeyList(ctx, l.AgentKeys, cmd.Grant)
	return res, publicSpendError(err)
}

// keyListSettler is the half of the agent key list that records, outside any spend transaction, a transition the spend's check saw (A1674, SR B1): the check
// inside the transaction appends nothing, because the transaction holds the Record's chain head.
type keyListSettler interface {
	Settle(ctx context.Context, tenant string)
}

// settleKeyList runs after the spend transaction has ended, committed or rolled back, for a grant whose spend read the key list.
func settleKeyList(ctx context.Context, keys controller.AgentKeys, g controller.Grant) {
	if !readsKeyList(g) {
		return
	}
	if s, ok := keys.(keyListSettler); ok {
		s.Settle(ctx, g.TenantID)
	}
}

// spendOnce is Spend before its error is given its fixed public text (publicSpendError): the errors inside it still carry what the classification below reads.
func (l *Ledger) spendOnce(ctx context.Context, cmd controller.SpendCommand) (controller.SpendResult, error) {
	if l.SerializationAttempts < 1 {
		return controller.SpendResult{}, errNoSerializationAttempts
	}
	res, err := l.spendWithRetry(ctx, cmd)
	switch {
	case errors.Is(err, errNothingWritten):
		return res, nil
	case pgCode(err) == pgDispatchBudget:
		return controller.SpendResult{BudgetSpent: true}, nil // the transaction rolled back as a whole: nothing was spent, written or dispatched
	case errors.Is(err, controller.ErrKeyCollision):
		return controller.SpendResult{}, l.raiseCollision(ctx, cmd, err)
	case pgCode(err) == pgUniqueViolation || pgCode(err) == pgSerializationFailure || pgCode(err) == pgDeadlockDetected:
		// Another spend got there first, or the database could not serialise this one. If the grant is no longer
		// ISSUED the answer is a replay; if it still is, nothing was spent and the caller may try again (a serialization failure only after the last attempt).
		if final, ferr := l.grantIsFinal(ctx, cmd.Grant.TenantID, cmd.Grant.GrantID); ferr == nil && final {
			return controller.SpendResult{Replay: true}, nil
		}
		if pgCode(err) == pgSerializationFailure {
			// The database kept refusing the spend through every attempt: the typed answer "present the grant again" (ruling A339), with the database's own error as a cause.
			return controller.SpendResult{}, fixed("the spend did not commit and the grant is unspent: present it again", errors.Join(controller.ErrSpendRetryable, err))
		}
		return controller.SpendResult{}, fixed("the spend did not commit", err)
	case err != nil:
		return controller.SpendResult{}, err
	}
	return res, nil
}

// errNonceDiffers is the refusal of a spend whose grant carries another nonce than the stored one. It names no grant: the caller knows which one it presented.
var errNonceDiffers = newFixed("the nonce differs from the stored grant")

// errNothingWritten rolls back a transaction that has nothing to commit and still returns a result.
var errNothingWritten = errors.New(errPrefix + "nothing written")

func (l *Ledger) spend(ctx context.Context, tx pgx.Tx, cmd controller.SpendCommand) (controller.SpendResult, error) {
	g := cmd.Grant
	var status, nonce string
	var issuedAt time.Time
	err := tx.QueryRow(ctx, `SELECT status, nonce, created_at FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2`, g.TenantID, g.GrantID).Scan(&status, &nonce, &issuedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return controller.SpendResult{}, fixed("the grant does not exist", err)
	}
	if err != nil {
		return controller.SpendResult{}, fixed("the grant could not be read", err)
	}
	if status != statusIssued {
		return controller.SpendResult{Replay: true}, nil
	}
	if nonce != g.Nonce {
		return controller.SpendResult{}, errNonceDiffers
	}
	// The second window check, at the commitment itself (A2079; design v4.3 §11.1 step 1; INV-03; decision-grant.v1 not_before and expires_at): E2 checked
	// not_before <= now < expires_at before the slow steps, and a grant outside that window now is never spent. The same clock as E2; a value that does not parse is
	// no window, so nothing is spent. Expired names the refusal on either side, as E2's VoidExpired does.
	if outsideWindow(l.Clock.Now(), g.NotBefore, g.ExpiresAt) {
		return controller.SpendResult{Expired: true}, nil
	}
	tenantWide := brake.Mark{Scope: brake.Scope{Kind: brake.Tenant}}
	if err := tx.QueryRow(ctx, `SELECT kill_switch, kill_switch_engaged_at FROM tenant WHERE tenant_id = $1`, g.TenantID).Scan(&tenantWide.Engaged, &tenantWide.LastEngagedAt); err != nil {
		return controller.SpendResult{}, fixed("the kill switch could not be read", err)
	}
	// The scoped brake, in the fixed lock order: the tenant's switch above, then the capability's scope, then the principal's (A835, A866). It is read in this serializable transaction, so an engage that
	// commits between this read and the commit makes one of the two fail with 40001 and the retry sees it.
	// An engage voids the grants that were open (migration 0073 for a scope, 0221 for the whole tenant, A1959): a brake that was engaged and cleared since this grant was issued still stops it.
	marks, err := scopeMarks(ctx, tx, g.TenantID)
	if err != nil {
		return controller.SpendResult{}, fixed("the scoped brake could not be read", err)
	}
	if _, hit := brake.Stopped(append([]brake.Mark{tenantWide}, marks...), g.CapabilityID, g.PrincipalID, issuedAt); hit {
		return controller.SpendResult{WritesDisabled: true}, nil
	}
	superseded, err := policySuperseded(ctx, tx, g)
	if err != nil {
		return controller.SpendResult{}, fixed("the active policy version could not be read", err)
	}
	if superseded {
		return controller.SpendResult{PolicySuperseded: true}, nil
	}
	if superseded, err = intentSuperseded(ctx, tx, g); err != nil {
		return controller.SpendResult{}, fixed("the latest intent could not be read", err)
	}
	if superseded {
		return controller.SpendResult{IntentSuperseded: true}, nil
	}
	// The mode, as the policy version above: E6b read it before the target was read, and an operator may have turned the capability off since (REQ-TRU-017; INV-17). A change that commits after this
	// transaction took its snapshot is ordered after the spend, as a change of the kill switch or of the policy is.
	if l.Modes != nil {
		answer, err := l.Modes.CheckIn(ctx, tx, g)
		if err != nil {
			return controller.SpendResult{}, fixed("the capability's mode could not be read", err)
		}
		if reason := controller.ModeVoidOf(answer); reason != "" {
			return controller.SpendResult{ModeVoid: reason}, nil
		}
	}
	now := l.Clock.Now()
	// The connector's qualification, as the mode above: E7 read it, and an operator may have lowered or withdrawn it since, or it may have expired (REQ-EXE-010; INV-03, INV-34). What is recorded with the
	// effect slot is then what this read found.
	verdict, facts, err := tierIn(ctx, tx, l.Quals, g.TenantID, cmd.Tier, now)
	if err != nil {
		return controller.SpendResult{}, fixed("the connector's qualification could not be read", err)
	}
	if verdict.Action != connector.ActionDispatch {
		return controller.SpendResult{TierRefusal: verdict}, nil
	}
	if cmd.Facts != nil {
		cmd.Facts = &facts
	}
	var attempt int64
	err = tx.QueryRow(ctx, `INSERT INTO idempotency_record AS ir (tenant_id, idempotency_key, logical_action, params_hash, attempt, status, last_grant_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 1, 'DISPATCHING', $5, $6, $6)
		ON CONFLICT (tenant_id, idempotency_key) DO UPDATE
		   SET attempt = ir.attempt + 1, status = 'DISPATCHING', last_grant_id = EXCLUDED.last_grant_id, updated_at = EXCLUDED.updated_at
		 WHERE ir.params_hash = EXCLUDED.params_hash AND ir.logical_action = EXCLUDED.logical_action
		RETURNING attempt`, g.TenantID, cmd.IdempotencyKey, cmd.LogicalAction, g.ParamsHash, g.GrantID, now).Scan(&attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return controller.SpendResult{}, controller.ErrKeyCollision
	}
	if err != nil {
		return controller.SpendResult{}, fixed("the idempotency record could not be written", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		g.GrantID, g.TenantID, g.Nonce, cmd.IdempotencyKey, attempt, now); err != nil {
		return controller.SpendResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE decision_grant SET status = 'SPENT' WHERE tenant_id = $1 AND grant_id = $2`, g.TenantID, g.GrantID); err != nil {
		return controller.SpendResult{}, fixed("the grant could not be marked spent", err)
	}
	if cmd.GovernedWrite || g.SlotKey != "" {
		// A1005: a decision-grant.v2 grant that names a slot key needs its slot whatever the plan step says. A943, A888: the slot of a governed write is reserved in the transaction that spends the grant (the database checks that the grant_spend row above is this transaction's own).
		// Any answer but RESERVED means the write must not be sent: the result is returned with nothing spent, which rolls the whole transaction back (spendWithRetry) and leaves the grant ISSUED.
		answer, err := reserveSlot(ctx, tx, cmd)
		if err != nil {
			return controller.SpendResult{}, fixed("the effect slot could not be reserved", err)
		}
		if answer != slotReserved {
			// SR condition (3) on noema#1584: a revoked agent is answered as revoked whatever the slot answers, so its grant is voided, never left ISSUED for another
			// try. This path ends here, so this is its one read of the key list (A2283).
			if refused := agentRefusal(ctx, l.AgentKeys, g, now); refused != (controller.SpendResult{}) {
				return refused, nil
			}
			return controller.SpendResult{SlotAnswer: answer}, nil
		}
		// A1662, PERD 32.4: the slot is DISPATCHED in this transaction, so the event that says so is appended here, before anything is sent; if it cannot be, nothing is spent or dispatched.
		if err := l.record(ctx, tx, g.TenantID, g.CorrelationID, g.GrantID, eventSlotDispatched, "", "", slotDispatched(g, cmd.Facts)); err != nil {
			return controller.SpendResult{}, fixed("the Record event EFFECT_SLOT_DISPATCHED could not be appended", err)
		}
	}
	if err := l.record(ctx, tx, g.TenantID, g.CorrelationID, g.GrantID, eventGrantSpent, "", "",
		map[string]any{"grant_id": g.GrantID, "nonce": g.Nonce, "idempotency_key": cmd.IdempotencyKey, "attempt": attempt}); err != nil {
		return controller.SpendResult{}, fixed("the Record event GRANT_SPENT could not be appended", err)
	}
	if err := l.record(ctx, tx, g.TenantID, g.CorrelationID, g.GrantID, eventDispatchAttempted, "", "",
		map[string]any{"idempotency_key": cmd.IdempotencyKey, "attempt": attempt, "params_hash": g.ParamsHash, "logical_action": cmd.LogicalAction,
			"capability": g.CapabilityID, "target_ref": g.TargetRef}); err != nil {
		return controller.SpendResult{}, fixed("the Record event DISPATCH_ATTEMPTED could not be appended", err)
	}
	// BEN-39 P4 (OD-P-228 point 4, S4, INV-03): for an agent's grant the key list is the last read before the commit, and the only one on this path (A2283). A non-Spent result rolls the whole transaction back
	// (spendWithRetry), so the grant stays ISSUED and nothing above is kept; the Controller then refuses (INVALID) or voids (revoked).
	if refused := agentRefusal(ctx, l.AgentKeys, g, now); refused != (controller.SpendResult{}) {
		return refused, nil
	}
	return controller.SpendResult{Spent: true, Attempt: attempt}, nil
}

// errNoQualificationReader is a spend that must check a connector's tier and has nothing to read it with.
var errNoQualificationReader = newFixed("the grant store has no qualification reader")

// tierIn asks the tier gate's question again in the spend's transaction.
func tierIn(ctx context.Context, tx pgx.Tx, quals QualificationReader, tenantID string, t controller.TierCheck, now time.Time) (connector.Verdict, controller.DispatchFacts, error) {
	if quals == nil {
		return connector.Verdict{}, controller.DispatchFacts{}, errNoQualificationReader
	}
	q, err := quals.QualificationIn(ctx, tx, tenantID, t.ConnectorRef, t.Command)
	if err != nil {
		return connector.Verdict{}, controller.DispatchFacts{}, err
	}
	v, facts := t.Judge(q, now)
	return v, facts, nil
}

// slotDispatched is the payload of EFFECT_SLOT_DISPATCHED (record-event.v4 minor 4.6, A1662), in the generated contract type. The slot, the grant, the capability and the decision are the grant's own;
// rests_on_absence is true exactly when the reserved epoch is after the slot's first, which only a release on a recorded finding of absence opens (A921): the epoch is the one this spend reserved
// (reserveSlot refuses any other). The mode, the tier, its currentness and the correction flag are what the tier gate read last, in this transaction (controller.DispatchFacts), and are left out when the step is not a
// governed write, so a reader finds them missing and never assumes them.
func slotDispatched(g controller.Grant, facts *controller.DispatchFacts) contracts.RecordEventV4EffectSlotDispatchedPayload {
	rests := restsOnAbsence(g.SlotEpoch)
	p := contracts.RecordEventV4EffectSlotDispatchedPayload{SlotKey: contracts.CommonV2SlotKey(g.SlotKey), SlotEpoch: g.SlotEpoch, GrantId: contracts.CommonV1GrantId(g.GrantID),
		CapabilityId: contracts.CommonV1PackId(g.CapabilityID), RestsOnAbsence: &rests}
	if g.DecisionID != "" {
		d := contracts.CommonV1DecisionId(g.DecisionID)
		p.DecisionId = &d
	}
	if facts != nil {
		mode := contracts.RecordEventV4EffectSlotDispatchedPayloadMode(facts.Mode)
		tier := contracts.RecordEventV4EffectSlotDispatchedPayloadQualifiedTier(facts.QualifiedTier)
		current, correction := facts.QualificationCurrent, facts.Correction
		p.Mode, p.QualificationCurrent, p.Correction = &mode, &current, &correction
		if facts.QualifiedTier != "" {
			p.QualifiedTier = &tier
		}
	}
	return p
}

// restsOnAbsence: a slot epoch after the first is opened only by a release on a recorded finding of absence (A921), so a dispatch at such an epoch rests on that absence.
func restsOnAbsence(epoch int64) bool { return epoch > 1 }

// slotReserved is the answer of effect_slot_reserve that permits a dispatch (INV-37); every other answer (REMEDY_SLOT_TAKEN, VERIFY_BY_KEY, ALREADY_CORRECTED) forbids it.
const slotReserved = "RESERVED"

// slotEpochStale is the answer of a spend whose grant names another epoch than the one the slot reserved (A1005): nothing is written, and the grant stays ISSUED (A986).
const slotEpochStale = "SLOT_EPOCH_STALE"

// reserveSlot reserves the grant's slot in the spend transaction (migration 0049) and, when the slot is the grant's, marks it DISPATCHED for the holding grant: the spend is the last step
// before the write, so a concurrent retry of the same holder, or a later one, is told to verify by the key instead of sending (A888, Codex P1 on noema#1181). The holder's logical key is the
// write's idempotency key (A1005, A916): the capability is an attribute of the slot, never part of its key (INV-31). The database refuses a grant with no slot key, another slot's key, an unspent grant and a spend made inside a savepoint (A944).
func reserveSlot(ctx context.Context, tx pgx.Tx, cmd controller.SpendCommand) (string, error) {
	g := cmd.Grant
	var epoch int
	var state, result string
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT slot_epoch, state, taken, result FROM effect_slot_reserve($1, $2, $3, $4, $5)`,
		g.SlotKey, g.CapabilityID, cmd.IdempotencyKey, g.GrantID, g.DecisionID).Scan(&epoch, &state, &taken, &result); err != nil {
		return "", err
	}
	if result != slotReserved {
		return result, nil
	}
	if int64(epoch) != g.SlotEpoch {
		// A1005, INV-37: the epoch signed in the grant is the epoch this spend reserves. A grant for another epoch (a stale one, for a slot released since, or one with none) reserves nothing:
		// the result is returned with nothing spent, which rolls the reservation back with the spend and leaves the grant ISSUED.
		return slotEpochStale, nil
	}
	if _, err := tx.Exec(ctx, `SELECT effect_slot_advance($1, $2, 'DISPATCHED', $3)`, g.SlotKey, epoch, g.GrantID); err != nil {
		return "", err
	}
	return result, nil
}

// grantIsFinal reports that the grant has left ISSUED (spent, void or expired), read outside the failed transaction.
func (l *Ledger) grantIsFinal(ctx context.Context, tenantID, grantID string) (bool, error) {
	var status string
	if err := l.Pool.QueryRow(ctx, `SELECT status FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2`, tenantID, grantID).Scan(&status); err != nil {
		return false, err
	}
	return status != statusIssued, nil
}

// raiseCollision records SECURITY_EVENT IDEMPOTENCY_COLLISION in its own transaction (the spend was rolled back) and
// returns the sentinel the controller answers by voiding the grant (EC-E06, REQ-EXE-002). If the event cannot be
// written, the sentinel is returned together with that failure.
func (l *Ledger) raiseCollision(ctx context.Context, cmd controller.SpendCommand, sentinel error) error {
	werr := l.inTx(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		return l.record(ctx, tx, cmd.Grant.TenantID, cmd.Grant.CorrelationID, cmd.Grant.GrantID, eventSecurity, kindCollision, "",
			map[string]any{"idempotency_key": cmd.IdempotencyKey, "params_hash": cmd.Grant.ParamsHash, "logical_action": cmd.LogicalAction})
	})
	if werr != nil {
		return fixed("idempotency key collision, and its security event could not be recorded", errors.Join(sentinel, werr))
	}
	return sentinel
}

// policySuperseded reads, inside the spend transaction, the newest published version of the grant's own policy and reports that it is not the grant's (D8, A297; INV-26). E4 read the
// same publication before the spend; reading it again here makes the version check and the spend one serialisable decision, so a policy published between the two voids the grant instead of
// letting it run under a superseded version: exactly one of "published first" and "spent first" wins. A policy with no publication is left to E4, which voids it before the spend (fail closed there). A grant that names no policy version is
// refused here (A798): the result is the same refusal, nothing written and the grant left ISSUED for the Controller to void.
func policySuperseded(ctx context.Context, tx pgx.Tx, g controller.Grant) (bool, error) {
	id, version, ok := strings.Cut(g.PolicyVersion, "@")
	if !ok || id == "" || version == "" {
		return true, nil // A798: a grant that carries no policy version (or one without a policy id or a version) is refused at the spend: a missing version never reads as an unsuperseded one
	}
	var newest string
	err := tx.QueryRow(ctx, `SELECT version FROM policy_publication WHERE tenant_id = $1 AND policy_id = $2 ORDER BY version_key DESC LIMIT 1`, g.TenantID, id).Scan(&newest)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return id+"@"+newest != g.PolicyVersion, nil
}

// intentSuperseded reads, inside the spend transaction, the latest intent of the grant's investigation and reports that it is not the grant's (INP-01, A404; REQ-INT-004, INV-03). E3 read the same row
// before the spend; reading it here makes the check and the spend one decision: a new version and the spend both append to the tenant's Record, so one of the two waits for the other and a spend that
// read an older chain is tried again. An investigation with no stored intent is an error, as it is for E3: a grant cannot stand on an intent nobody stored, so nothing is spent.
func intentSuperseded(ctx context.Context, tx pgx.Tx, g controller.Grant) (bool, error) {
	var latest string
	err := tx.QueryRow(ctx, `SELECT intent_hash FROM admitted_intent WHERE tenant_id = $1 AND correlation_id = $2 ORDER BY version DESC LIMIT 1`, g.TenantID, g.CorrelationID).Scan(&latest)
	if err != nil {
		return false, err
	}
	return latest != g.IntentHash, nil
}

// scopeMarks reads the tenant's scopes that are engaged, or were engaged at some time, capability scopes before principal scopes (the lock order of A835).
func scopeMarks(ctx context.Context, tx pgx.Tx, tenantID string) ([]brake.Mark, error) {
	rows, err := tx.Query(ctx, `SELECT scope_kind, scope_key, engaged, last_engaged_at FROM kill_switch_scope WHERE tenant_id = $1 AND (engaged OR last_engaged_at > 'epoch')
		ORDER BY CASE scope_kind WHEN 'CAPABILITY' THEN 1 ELSE 2 END, scope_key`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []brake.Mark
	for rows.Next() {
		var kind, key string
		var m brake.Mark
		if err := rows.Scan(&kind, &key, &m.Engaged, &m.LastEngagedAt); err != nil {
			return nil, err
		}
		m.Scope = brake.Scope{Kind: brake.Kind(kind), Key: key}
		out = append(out, m)
	}
	return out, rows.Err()
}

// agentRefusal answers the agent key-list check for g, and the zero result when the spend may commit. A grant that is not an agent's (readsKeyList) never reads the list. An agent grant
// with no delegation, or with no list wired, is refused (fail closed): nothing can authorise it.
func agentRefusal(ctx context.Context, keys controller.AgentKeys, g controller.Grant, now time.Time) controller.SpendResult {
	if !readsKeyList(g) {
		return controller.SpendResult{}
	}
	if g.DelegationRef == nil {
		return controller.SpendResult{AgentCredentialRevoked: true}
	}
	if keys == nil {
		return controller.SpendResult{AgentKeysInvalid: true}
	}
	listValid, authorized := keys.DelegationStatus(ctx, g.TenantID, string(*g.DelegationRef), g.PrincipalID, g.CapabilityID, now) // the grant's principal, from the session (INV-12, A1831)
	switch {
	case !listValid:
		return controller.SpendResult{AgentKeysInvalid: true}
	case !authorized:
		return controller.SpendResult{AgentCredentialRevoked: true}
	case g.ActorKind == nil || *g.ActorKind != contracts.EnumsV2ActorKindAGENT:
		// A1677: "Missing means refuse, not human." The revocation is read above whatever the kind; a delegated grant whose signed kind is missing or not AGENT
		// never spends, even on an authorised delegation.
		return controller.SpendResult{AgentCredentialRevoked: true}
	}
	return controller.SpendResult{}
}

// readsKeyList: the spend reads the agent key list for g. A grant is an agent's when its signed actor_kind says AGENT or when it carries a delegation (A1677):
// a delegation ties it to an agent whatever its kind says, and a missing kind is never read as human. A grant with neither (a human grant, v1 or v2) keeps
// the human path and never reads the list.
func readsKeyList(g controller.Grant) bool {
	return g.DelegationRef != nil || (g.ActorKind != nil && *g.ActorKind == contracts.EnumsV2ActorKindAGENT)
}

// outsideWindow says whether now is outside a grant's window, not_before <= now < expires_at (E2's rule; decision-grant.v1). A bound that does not parse is no window.
func outsideWindow(now time.Time, notBefore, expiresAt string) bool {
	nb, nerr := time.Parse(time.RFC3339, notBefore)
	ex, eerr := time.Parse(time.RFC3339, expiresAt)
	return nerr != nil || eerr != nil || now.Before(nb) || !now.Before(ex)
}
