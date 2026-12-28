package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// receipt_refusal.go: the alarm of a stored receipt that failed re-verification (OBS-06; A1790(a), interim, relayed; REQ-SEC-005, REQ-AUD-001, REQ-AUD-006, REQ-OBS-001; INV-04, INV-11, INV-12;
// AGENT-13, AGENT-21; migration 0102). The request source refuses a receipt that is not found VALID before the verifier sees it, so the verifier's SECURITY_EVENT never exists for it; this writes
// the event instead.

var _ request.StoredReceiptAlarm = (*Store)(nil)

// ErrNoRecorder is returned for a store that cannot append to the Record: with no appender the alarm cannot be written, and it is never skipped.
var ErrNoRecorder = errors.New(errPrefix + "the store has no Record appender")

// RaiseStoredReceiptInvalid appends ONE SECURITY_EVENT SIGNATURE_INVALID for the stored receipt r, once per receipt: the first call writes the event and the row that remembers it in one
// transaction; any later call, whether sequential or concurrent, finds the row and appends nothing (it returns nil: the alarm exists). The event is the verifier's own kind, written by Outcome on
// the tenant's chain with the receipt as its object, and its payload holds the fixed cause, the receipt id and the attempt: never the signature, the key id or the document (all untrusted text).
// If the append fails, the transaction rolls back, no row is kept, the error is returned and the next call tries again. The tenant is the login's: the database refuses a receipt of another tenant.
func (s *Store) RaiseStoredReceiptInvalid(ctx context.Context, r verifier.Receipt) error {
	if err := needDeadline(ctx); err != nil {
		return err
	}
	if s.RollbackTimeout <= 0 {
		return errors.New(errPrefix + "the store needs a positive rollback timeout")
	}
	if s.Rec == nil {
		return ErrNoRecorder
	}
	if r.TenantID == "" || r.ReceiptID == "" || r.CorrelationID == "" {
		return errors.New(errPrefix + "the stored receipt names no tenant, receipt or correlation")
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	raised, err := s.raise(ctx, tx, r)
	if err != nil || !raised {
		rbErr := rollback(ctx, tx, s.RollbackTimeout)
		if err != nil {
			return errors.Join(err, rbErr)
		}
		return rbErr // nothing was written: the receipt was already refused once
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%scommit the alarm of receipt %s: %w", errPrefix, r.ReceiptID, err)
	}
	return nil
}

// raise writes the row and the event in tx. It reports false when the row already exists: the primary key makes a concurrent second insert wait for the first transaction, and then do nothing.
func (s *Store) raise(ctx context.Context, tx pgx.Tx, r verifier.Receipt) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO outcome_receipt_refusal (tenant_id, receipt_id) VALUES ($1, $2) ON CONFLICT (tenant_id, receipt_id) DO NOTHING`, r.TenantID, r.ReceiptID)
	if err != nil {
		return false, fmt.Errorf("%sremember the refusal of receipt %s: %w", errPrefix, r.ReceiptID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	v := verifier.VerdictDoc{TenantID: r.TenantID, CorrelationID: r.CorrelationID}
	payload := map[string]any{"cause": request.CauseStoredReceiptFailedReverification, "receipt_id": r.ReceiptID, "attempt": r.Attempt}
	if err := s.record(ctx, tx, v, eventSecurity, securityKind, r.ReceiptID, payload); err != nil {
		return false, err
	}
	return true, nil
}
