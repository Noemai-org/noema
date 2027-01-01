package trustpg2

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// approvalVersion is the record-event minor that defines the approval member of CONFIRMATION_RECEIVED.
const approvalVersion = "4.14"

// ErrNoApprovalSigner is returned for an approval with evidence and no signer of Trust: nothing is appended, so the store keeps no answer (fail closed, EC-E16).
var ErrNoApprovalSigner = errors.New("trustpg2: Trust's signer for approval evidence is not wired")

// approval is the approval member of the event (TRU-15; REQ-TRU-009): the facts, signed by Trust over the binding hash and the event's own identity, so the evidence cannot be moved to another
// tenant, request, answer or approver.
func (r RecordEvents) approval(ctx context.Context, e ReceivedEvent, actor string) (map[string]any, error) {
	if r.Signer == nil {
		return nil, ErrNoApprovalSigner
	}
	f := e.Approval
	at := f.AuthenticatedAt.UTC().Format(time.RFC3339Nano)
	sig, err := grants.SignApprovalEvidence(ctx, r.Signer, grants.ApprovalEvidence{TenantID: e.TenantID, CorrelationID: e.CorrelationID, Actor: actor, ConfirmationRequestID: e.RequestID, ConfirmationID: e.EventID,
		Accepted: e.Accepted, Method: f.Method, AuthenticatedAt: at, Channel: f.Channel, BindingHash: f.BindingHash})
	if err != nil {
		return nil, fmt.Errorf("sign the approval evidence: %w", err)
	}
	method := make([]any, len(f.Method))
	for i, m := range f.Method {
		method[i] = m
	}
	return map[string]any{"method": method, "authenticated_at": at, "channel": f.Channel, "binding_hash": f.BindingHash, "sig": map[string]any{"key_id": sig.KeyId, "value": sig.Value}}, nil
}
