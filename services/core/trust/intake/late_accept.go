package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// lateAccepter is what a Confirmations port that keeps answers also says: whether a person accepted this very intent for other evidence than the evidence read now (INV-25). True comes with the
// Refused answer that names the request; it writes nothing.
type lateAccepter interface {
	LateAccept(ctx context.Context, a AdmittedIntent, evidenceHash string) (Confirmation, bool, error)
}

// lateAcceptOverCompensation says, for a write that a confirmed compensation blocks, whether a person had accepted it before (US-18; REQ-TRU-009, A897). The freeze stops the write either way (A1965).
// The person is owed the refusal of their acceptance: a REJECT that names the old request, so that the new state is explained, and not a handoff of a matter that has already ended well. PERD 23.3 lets
// only T13 refuse a confirmation, so T10 keeps the answer and goes on. The policy is still asked, for the basis and its own layer; its REJECT is the same end and does not hide the request, and T13 refuses whatever it permits, so no later
// step is reached. A contradiction is never such
// an end: it keeps its handoff (INV-20). False when nobody accepted, and the caller escalates as before.
func (e *evaluation) lateAcceptOverCompensation(ctx context.Context, rec Reconciliation) (bool, error) {
	port, ok := e.svc.Ports.Confirmations.(lateAccepter)
	if !ok || rec.Classification != reconcile.CompensationConfirmed {
		return false, nil
	}
	c, late, err := port.LateAccept(ctx, *e.intent, e.confirmationBindingEvidenceHash)
	if err != nil || !late {
		return false, err
	}
	if c.Status != ConfirmationRefused || c.RefusalReason != "" || !requestIDRe.MatchString(c.RequestID) {
		return false, errAnswer
	}
	e.lateAccept = &c
	return true, nil
}
