package recorder

import (
	"context"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// A1290 (interim, relayed; REQ-AUD-001, REQ-AMB-002, REQ-RES-001; RES-02): the two Trust events of the evaluation that no code wrote, CANDIDATES_RESOLVED and STATE_RECONCILED. Both are written
// by core-trust, in the caller's transaction, and refused before anything is written when the request is malformed. A Request carries them when the evaluation ran the step; the Writer appends them
// in the decision's own transaction, before DECISION_MADE, so the decision and its events commit together or not at all (EC-E16).

var (
	reconcileRe = regexp.MustCompile(`\Arec_[0-9A-Za-z]{2,32}\z`)
	sourceRe    = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}\z`)
)

// ResolutionRequest is one candidate ranking to record. SetID is the cns_ object the Candidates adapter named for the read; empty, the Writer mints one.
type ResolutionRequest struct {
	TenantID      string
	CorrelationID string
	SetID         string
	Resolution    candidaterank.Resolution
}

// ReconciliationRequest is one reconciliation to record: the derived classification (PERD 22.3), the fact status of the sealed items it was made from and, when the items name one source, that source.
type ReconciliationRequest struct {
	TenantID       string
	CorrelationID  string
	Classification string
	FactStatus     string
	Source         string
}

// AppendCandidatesResolved appends one CANDIDATES_RESOLVED event, in tx: the payload is the resolution's AuditPayload (identifiers and scores only), the object is the candidate set. The caller
// commits or rolls back; a request that is not well formed is ErrRequest, before anything is written.
func (w *Writer) AppendCandidatesResolved(ctx context.Context, tx pgx.Tx, r ResolutionRequest) error {
	if err := w.eventReady(ctx); err != nil {
		return err
	}
	if err := checkResolution(r); err != nil {
		return err
	}
	set := r.SetID
	if set == "" {
		id, err := w.IDs.ID("cns")
		if err != nil || !candidateSetRe.MatchString(id) {
			return fmt.Errorf("%w: candidate set id: %v", ErrRequest, err)
		}
		set = id
	}
	if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: candidaterank.EventType,
		ObjectRef: set, Payload: r.Resolution.AuditPayload()}); err != nil {
		return fmt.Errorf("%sappend CANDIDATES_RESOLVED: %w", errPrefix, err)
	}
	return nil
}

// AppendStateReconciled appends one STATE_RECONCILED event, in tx: the classification and the fact status, and the source when there is one; the object is a rec_ ID the Writer mints.
func (w *Writer) AppendStateReconciled(ctx context.Context, tx pgx.Tx, r ReconciliationRequest) error {
	if err := w.eventReady(ctx); err != nil {
		return err
	}
	if err := checkReconciliation(r); err != nil {
		return err
	}
	id, err := w.IDs.ID("rec")
	if err != nil || !reconcileRe.MatchString(id) {
		return fmt.Errorf("%w: reconciliation id: %v", ErrRequest, err)
	}
	payload := map[string]any{"classification": r.Classification, "fact_status": r.FactStatus}
	if r.Source != "" {
		payload["source"] = r.Source
	}
	if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: "STATE_RECONCILED",
		ObjectRef: id, Payload: payload}); err != nil {
		return fmt.Errorf("%sappend STATE_RECONCILED: %w", errPrefix, err)
	}
	return nil
}

func (w *Writer) eventReady(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		return fmt.Errorf("%sthe context needs a deadline", errPrefix)
	}
	if w == nil || w.Appender == nil || w.IDs == nil {
		return fmt.Errorf("%swriter is not configured", errPrefix)
	}
	return nil
}

func checkResolution(r ResolutionRequest) error {
	switch {
	case !tenantRe.MatchString(r.TenantID), !correlationRe.MatchString(r.CorrelationID):
		return fmt.Errorf("%w: the tenant or the correlation is not in the contract's form", ErrRequest)
	case r.SetID != "" && !candidateSetRe.MatchString(r.SetID):
		return fmt.Errorf("%w: the candidate set id is not in the contract's form", ErrRequest)
	case r.Resolution.State == "":
		return fmt.Errorf("%w: the resolution has no state", ErrRequest)
	}
	return nil
}

func checkReconciliation(r ReconciliationRequest) error {
	if !tenantRe.MatchString(r.TenantID) || !correlationRe.MatchString(r.CorrelationID) {
		return fmt.Errorf("%w: the tenant or the correlation is not in the contract's form", ErrRequest)
	}
	if _, ok := reconcile.ParseClassification(r.Classification); !ok {
		return fmt.Errorf("%w: the classification is not one of PERD 22.3", ErrRequest)
	}
	switch contracts.EnumsV1FactStatus(r.FactStatus) {
	case contracts.EnumsV1FactStatusKNOWN, contracts.EnumsV1FactStatusINFERRED, contracts.EnumsV1FactStatusAMBIGUOUS, contracts.EnumsV1FactStatusUNAVAILABLE,
		contracts.EnumsV1FactStatusSTALE, contracts.EnumsV1FactStatusCONTRADICTORY, contracts.EnumsV1FactStatusUNKNOWN, contracts.EnumsV1FactStatusUNAUTHORIZED:
	default:
		return fmt.Errorf("%w: the fact status is not a fact status", ErrRequest)
	}
	if r.Source != "" && !sourceRe.MatchString(r.Source) {
		return fmt.Errorf("%w: the source is not a source name", ErrRequest)
	}
	return nil
}

// checkStateEvents refuses a Request whose step events are malformed, or whose tenant or correlation is not the Request's own, before anything is written.
func (w *Writer) checkStateEvents(r Request) error {
	if r.Resolution != nil {
		if r.Resolution.TenantID != r.TenantID || r.Resolution.CorrelationID != r.CorrelationID {
			return fmt.Errorf("%w: the resolution is not of this decision's tenant and correlation", ErrRequest)
		}
		if err := checkResolution(*r.Resolution); err != nil {
			return err
		}
	}
	if r.Reconciliation != nil {
		if r.Reconciliation.TenantID != r.TenantID || r.Reconciliation.CorrelationID != r.CorrelationID {
			return fmt.Errorf("%w: the reconciliation is not of this decision's tenant and correlation", ErrRequest)
		}
		if err := checkReconciliation(*r.Reconciliation); err != nil {
			return err
		}
	}
	return w.checkFreeze(r)
}

// appendStateEvents appends the events the evaluation's steps made, in the decision's transaction and in the order of the steps (T7 to T9, then T10 and the freeze row it asks for).
func (w *Writer) appendStateEvents(ctx context.Context, tx pgx.Tx, r Request) error {
	freeze, err := w.pendingFreeze(ctx, tx, r)
	if err != nil {
		return err
	}
	if r.Resolution != nil {
		if err := w.AppendCandidatesResolved(ctx, tx, *r.Resolution); err != nil {
			return err
		}
	}
	if r.Reconciliation != nil {
		if err := w.AppendStateReconciled(ctx, tx, *r.Reconciliation); err != nil {
			return err
		}
	}
	if freeze != nil {
		if _, err := w.Appender.Append(ctx, tx, *freeze); err != nil {
			return fmt.Errorf("%sappend %s: %w", errPrefix, freeze.EventType, err)
		}
	}
	return nil
}
