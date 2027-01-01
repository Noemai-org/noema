package controller

import (
	"context"
	"fmt"
	"time"
)

// SettleError is the failure to write the summary Record events of ended signing outages after a pass (SEC-24, A2133). It is not a failure of the receipts the pass wrote: the count Recover returns
// beside it is true, and those receipts stand. A caller that alerts or backs off on the receipt path tells it from one with errors.As.
type SettleError struct{ Err error }

func (e *SettleError) Error() string { return errPrefix + "settle signing outages: " + e.Err.Error() }
func (e *SettleError) Unwrap() error { return e.Err }

// Recover is the recovery sweeper of PERD section 27.1: a spent attempt with no receipt (the process died
// between E8 and E11) gets a receipt with OUTCOME_UNKNOWN, which Outcome then verifies against the target.
// It never dispatches and has no reference to the Dispatcher (EC-E09, REQ-EXE-006). It returns how many
// receipts it wrote; a receipt another writer wrote first is not an error. A failure to settle the signing outages comes back as a *SettleError beside the true count: the receipts stand.
func (c *Controller) Recover(ctx context.Context, tenantID string) (int, error) {
	return c.recoverWhere(ctx, tenantID, func(Pending) bool { return true })
}

// recoverWhere is Recover for the attempts that eligible accepts; an attempt it refuses is left as it is, for a later round.
func (c *Controller) recoverWhere(ctx context.Context, tenantID string, eligible func(Pending) bool) (int, error) {
	if _, ok := ctx.Deadline(); !ok {
		return 0, fmt.Errorf("%sthe context needs a deadline", errPrefix)
	}
	pending, err := c.Ledger.Dispatching(ctx, tenantID)
	if err != nil {
		return 0, fmt.Errorf("%slist dispatching: %w", errPrefix, err)
	}
	written := 0
	for _, p := range pending {
		if !eligible(p) {
			continue
		}
		receiptID, err := c.IDs.ReceiptID()
		if err != nil {
			return written, fmt.Errorf("%smint receipt ID: %w: %v", errPrefix, ErrIDSource, err)
		}
		rc, err := c.sign(ctx, Receipt{ReceiptID: receiptID, GrantID: p.GrantID, TenantID: p.TenantID, CorrelationID: p.CorrelationID, IdempotencyKey: p.IdempotencyKey,
			LogicalAction: p.CapabilityID, Attempt: p.Attempt, DispatchedAt: p.SpentAt.UTC().Format(time.RFC3339Nano),
			TransportResult: transportSweeperNoReceipt, State: StateOutcomeUnknown})
		if err != nil {
			return written, err
		}
		ok, err := c.completeReceipt(ctx, rc)
		if err != nil {
			return written, fmt.Errorf("%scomplete: %w", errPrefix, err)
		}
		if ok {
			written++
			if c.Alerts != nil {
				c.Alerts.AttemptRecovered(p.TenantID, p.GrantID)
			}
		}
	}
	// SEC-24 (A2133): once the pass is done the sweeper settles the tenant's ended signing outages, one summary Record event for each. A failure leaves them to the next pass; it never undoes a receipt written above.
	if c.Outage != nil {
		if _, err := c.Outage.Settle(ctx, tenantID); err != nil {
			return written, &SettleError{Err: err}
		}
	}
	return written, nil
}
