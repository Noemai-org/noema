package ledger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

const (
	eventGrantVoided = "GRANT_VOIDED"
	eventReceipt     = "RECEIPT"

	topicRecoveryRequested = "recovery.requested"
	topicOutcomeVerify     = "outcome.verify"
)

// Void records a void grant (REQ-EXE-001): the grant is marked VOID, one RecoveryRequest addressed to Trust is
// inserted (unique per grant), an outbox event wakes Trust's side, and GRANT_VOIDED goes on the Record, all in one
// transaction. It happens once per grant: a grant that is no longer ISSUED (already void, or spent) is left alone.
func (l *Ledger) Void(ctx context.Context, g controller.Grant, reason controller.VoidReason, refusal *controller.Refusal) error {
	return l.inTx(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 FOR UPDATE`, g.TenantID, g.GrantID).Scan(&status)
		if err != nil {
			return fmt.Errorf("%sread grant %s to void it: %w", errPrefix, g.GrantID, err)
		}
		if status != statusIssued {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE decision_grant SET status = 'VOID' WHERE tenant_id = $1 AND grant_id = $2`, g.TenantID, g.GrantID); err != nil {
			return fmt.Errorf("%smark grant void: %w", errPrefix, err)
		}
		return l.addRecoveryRequest(ctx, tx, g.TenantID, g.CorrelationID, g.GrantID, reason, voidChange{from: statusIssued, policyVersion: g.PolicyVersion, refusal: refusal})
	})
}

// addRecoveryRequest is the part of a void that is the same whether the grant was void before its write or after it: one
// RecoveryRequest addressed to Trust (unique per grant), the outbox event that wakes Trust's side, and GRANT_VOIDED on the
// Record. It runs inside the caller's transaction.
func (l *Ledger) addRecoveryRequest(ctx context.Context, tx pgx.Tx, tenantID, correlationID, grantID string, reason controller.VoidReason, change voidChange) error {
	now := l.Clock.Now()
	rrq, err := l.IDs.ID("rrq")
	if err != nil {
		return fmt.Errorf("%srecovery request id: %w", errPrefix, err)
	}
	obx, err := l.IDs.ID("obx")
	if err != nil {
		return fmt.Errorf("%soutbox id: %w", errPrefix, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO recovery_request (recovery_request_id, tenant_id, grant_id, reason, created_at) VALUES ($1, $2, $3, $4, $5)`,
		rrq, tenantID, grantID, string(reason), now); err != nil {
		return fmt.Errorf("%sinsert recovery request: %w", errPrefix, err)
	}
	payload := map[string]any{"recovery_request_id": rrq, "grant_id": grantID, "reason": string(reason)}
	if err := l.outbox(ctx, tx, obx, tenantID, topicRecoveryRequested, payload); err != nil {
		return err
	}
	// The payload names the change of status, so that the earlier state stays visible next to GRANT_SPENT (PERD v1.18 REQ-EXE-004).
	body := map[string]any{"grant_id": grantID, "reason": string(reason), "from_status": change.from, "to_status": statusVoid}
	if change.receiptID != "" {
		body["receipt_id"] = change.receiptID
	}
	if change.policyVersion != "" { // S11: the policy version the grant was issued under, so a void by a policy change is told apart
		body["policy_version"] = change.policyVersion
	}
	if change.refusal != nil { // record-event.v4 minor 4.5 (A1154): the refusal of a capability names its errors.v4 code and the capability, never free text
		body["refusal_reason"] = change.refusal.Reason
		body["capability_id"] = change.refusal.CapabilityID
	}
	return l.record(ctx, tx, tenantID, correlationID, grantID, eventGrantVoided, "", string(reason), body)
}

// voidChange is the status a void leaves and, for a void made by a receipt, the receipt that confirmed it.
type voidChange struct {
	from          string
	receiptID     string
	policyVersion string
	refusal       *controller.Refusal
}

func (l *Ledger) outbox(ctx context.Context, tx pgx.Tx, id, tenantID, topic string, payload any) error {
	body, err := crypto.CanonicalJSON(payload)
	if err != nil {
		return fmt.Errorf("%soutbox payload: %w", errPrefix, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO outbox_event (outbox_id, tenant_id, topic, payload, created_at) VALUES ($1, $2, $3, $4::jsonb, $5)`,
		id, tenantID, topic, string(body), l.Clock.Now()); err != nil {
		return fmt.Errorf("%sinsert outbox event: %w", errPrefix, err)
	}
	return nil
}

// Complete is E11: in one transaction, insert the signed receipt (one per grant and attempt; the first writer
// wins), mark the idempotency record RECEIPTED (only when this is its latest attempt), append RECEIPT and enqueue
// the Outcome verification. It returns false, and writes nothing else, when a receipt for this grant and attempt
// already exists.
//
// A REJECTED_STALE_VERSION receipt also voids the grant (REQ-EXE-004, INV-27, US-19; PERD v1.18 38.2): in the same
// transaction, after RECEIPT, the grant moves SPENT -> VOID and the RecoveryRequest to Trust, its outbox event and
// GRANT_VOIDED{REJECTED_STALE_VERSION} are written. The trigger decision_grant_guard (migration 0002) permits the move
// only because the receipt is a confirmed refusal. If any write fails, none is kept, and the attempt stays DISPATCHING
// for the sweeper (OUTCOME_UNKNOWN). GRANT_SPENT stays on the Record.
func (l *Ledger) Complete(ctx context.Context, r controller.Receipt) (bool, error) {
	written := false
	err := l.inTx(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		doc := r.Document()
		doc["sig"] = map[string]any{"key_id": r.Sig.KeyID, "value": r.Sig.Value}
		body, err := crypto.CanonicalJSON(doc)
		if err != nil {
			return fmt.Errorf("%sreceipt json: %w", errPrefix, err)
		}
		raw := r.TransportResult
		if r.RawCode != "" {
			raw += ":" + r.RawCode
		}
		ack := r.ExternalAck
		now := l.Clock.Now()
		// The only path to execution_receipt: receipt_insert, owned by the migration role. Its trigger verifies the Ed25519 signature over the
		// signed bytes (DEC-2026-11-01 D7, D8, D12); a forged or unverifiable receipt raises NS001 and nothing of this transaction is kept.
		var inserted bool
		err = tx.QueryRow(ctx, `SELECT receipt_insert($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::jsonb, $12, $13, $14, $15)`,
			r.ReceiptID, r.TenantID, r.GrantID, r.Attempt, r.IdempotencyKey, r.LogicalAction, string(r.State), raw, ack, r.DispatchedAt, string(body),
			r.Sig.KeyID, r.Sig.Value, r.SignedJCS, now).Scan(&inserted)
		if err != nil {
			return fmt.Errorf("%sinsert receipt: %w", errPrefix, err)
		}
		if !inserted {
			return errNothingWritten
		}
		if _, err := tx.Exec(ctx, `UPDATE idempotency_record SET status = 'RECEIPTED', external_ref = COALESCE($4, external_ref), updated_at = $5
			WHERE tenant_id = $1 AND idempotency_key = $2 AND attempt = $3`, r.TenantID, r.IdempotencyKey, r.Attempt, ack, now); err != nil {
			return fmt.Errorf("%supdate idempotency record: %w", errPrefix, err)
		}
		obx, err := l.IDs.ID("obx")
		if err != nil {
			return fmt.Errorf("%soutbox id: %w", errPrefix, err)
		}
		if err := l.outbox(ctx, tx, obx, r.TenantID, topicOutcomeVerify,
			map[string]any{"receipt_id": r.ReceiptID, "grant_id": r.GrantID, "attempt": r.Attempt, "idempotency_key": r.IdempotencyKey}); err != nil {
			return err
		}
		written = true
		doc["raw_status"] = raw
		if err := l.record(ctx, tx, r.TenantID, r.CorrelationID, r.GrantID, eventReceipt, "", "", doc); err != nil {
			return err
		}
		if r.State == controller.StateRejectedStaleVersion {
			// PERD v1.18 38.2: SPENT -> VOID. The guard (migration 0002) lets the update through only because the receipt
			// inserted above is a confirmed refusal; it refuses any other receipt, and the whole transaction with it.
			tag, err := tx.Exec(ctx, `UPDATE decision_grant SET status = 'VOID' WHERE tenant_id = $1 AND grant_id = $2 AND status = 'SPENT'`, r.TenantID, r.GrantID)
			if err != nil {
				return fmt.Errorf("%svoid the spent grant: %w", errPrefix, err)
			}
			if tag.RowsAffected() != 1 {
				return fmt.Errorf("%svoid the spent grant %s: it is not SPENT", errPrefix, r.GrantID)
			}
			if err := l.addRecoveryRequest(ctx, tx, r.TenantID, r.CorrelationID, r.GrantID, controller.VoidTargetVersionStale, voidChange{from: statusSpent, receiptID: r.ReceiptID}); err != nil {
				return err
			}
		}
		return l.at(PointInCompleteTxBeforeCommit) // after every write of the receipt, before the commit: nothing above is kept if the hook fails
	})
	if pgCode(err) == pgSignatureNotVerified {
		return false, fmt.Errorf("%w: %v", controller.ErrSignatureRefused, err)
	}
	if errors.Is(err, errNothingWritten) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if written && r.State == controller.StateRejectedStaleVersion { // the transaction above has committed: the observer is told after it, never inside it (A1590)
		noteStaleVersion(ctx, staleNote{observer: l.Observe, timeout: l.ObserveTimeout, now: l.Clock.Now, log: l.Log, failed: l.OnObserveFailure,
			tenant: r.TenantID, grant: func(c context.Context) (string, string, error) { return grantSubject(c, l.Pool, r.TenantID, r.GrantID) }})
	}
	return written, nil
}

// VoidObserver is told of a stale-version void: its tenant, the capability and the verified principal of the grant (both empty when they could not be read) and the instant (EXE-13; A1530, A1590). The tripwire observer
// implements it; the composition root joins the two.
type VoidObserver interface {
	ObserveStaleVersion(v controller.StaleVersion)
}

// staleNote is what noteStaleVersion needs: the observer, the bound of the read of the grant, the clock, the log and the failure counter (both optional), the tenant and the read itself.
type staleNote struct {
	observer VoidObserver
	timeout  time.Duration
	now      func() time.Time
	log      *slog.Logger
	failed   func()
	tenant   string
	grant    func(context.Context) (principal, capability string, err error)
}

// noteStaleVersion tells the observer of a void that has already committed. It reads the grant's principal and capability on a context of its own, bounded by the timeout and not ended by the caller's context (the
// receipt is kept whatever becomes of the caller), tells the observer even when the read failed (with neither, so that no rule counts it, A1530), and lets nothing out: a failure
// or a panic is logged as fixed text, with no value, and counted.
func noteStaleVersion(ctx context.Context, n staleNote) {
	if n.observer == nil {
		return
	}
	defer func() {
		if recover() != nil {
			n.fail("the observer or the read of the grant panicked")
		}
	}()
	v := controller.StaleVersion{TenantID: n.tenant}
	if n.timeout <= 0 {
		n.fail("no timeout for the read of the grant")
	} else {
		read, cancel := context.WithTimeout(context.WithoutCancel(ctx), n.timeout)
		p, c, err := n.grant(read)
		cancel()
		if err != nil {
			n.fail("the principal and the capability could not be read")
		} else {
			v.Principal, v.CapabilityID = p, c
		}
	}
	v.At = n.now()
	n.observer.ObserveStaleVersion(v)
}

func (n staleNote) fail(why string) {
	if n.failed != nil {
		n.failed()
	}
	if n.log != nil {
		n.log.Warn("tripwire: a stale-version void was not observed cleanly: " + why)
	}
}

// grantSubject is the principal_id the grant carries, which it took from the authenticated session (INV-12), and its capability_id, from the grant's own row.
func grantSubject(ctx context.Context, pool *pgxpool.Pool, tenantID, grantID string) (principal, capability string, err error) {
	var p, c *string
	if err := pool.QueryRow(ctx, `SELECT json->>'principal_id', json->>'capability_id' FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2`, tenantID, grantID).Scan(&p, &c); err != nil {
		return "", "", err
	}
	if p == nil || c == nil {
		return "", "", errors.New("the grant has no principal or no capability")
	}
	return *p, *c, nil
}

// Dispatching lists spent attempts that have no receipt: the sweeper's input (PERD 27.1, EC-E09).
func (l *Ledger) Dispatching(ctx context.Context, tenantID string) ([]controller.Pending, error) {
	if err := needDeadline(ctx); err != nil {
		return nil, err
	}
	rows, err := l.Pool.Query(ctx, `SELECT gs.grant_id, gs.tenant_id, dg.json->>'correlation_id', gs.idempotency_key, dg.json->>'capability_id', gs.spent_at, gs.attempt
		FROM grant_spend gs
		JOIN decision_grant dg ON dg.grant_id = gs.grant_id
		WHERE gs.tenant_id = $1
		  AND NOT EXISTS (SELECT 1 FROM execution_receipt r WHERE r.grant_id = gs.grant_id AND r.attempt = gs.attempt)
		ORDER BY gs.spent_at, gs.grant_id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("%slist dispatching: %w", errPrefix, err)
	}
	defer rows.Close()
	var out []controller.Pending
	for rows.Next() {
		var p controller.Pending
		var corr *string
		if err := rows.Scan(&p.GrantID, &p.TenantID, &corr, &p.IdempotencyKey, &p.CapabilityID, &p.SpentAt, &p.Attempt); err != nil {
			return nil, fmt.Errorf("%sscan dispatching: %w", errPrefix, err)
		}
		if corr != nil {
			p.CorrelationID = *corr
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
