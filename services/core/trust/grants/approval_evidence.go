package grants

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// ApprovalEvidence is what Trust signs of an approval it admitted on evidence of its own (TRU-15; REQ-TRU-009, INV-12, INV-25; record-event.v4 minor 4.14, ConfirmationApproval): how the approver
// authenticated, when, through which channel, and the binding hash of the exact action, together with every member of the event that says whose answer to which request it is. Each one is in the
// CONFIRMATION_RECEIVED event, so the event and Trust's public key are enough to check it.
type ApprovalEvidence struct {
	TenantID, CorrelationID, Actor, ConfirmationRequestID, ConfirmationID string
	Accepted                                                              bool
	Method                                                                []string
	AuthenticatedAt, Channel, BindingHash                                 string
}

func (e ApprovalEvidence) canonical(keyID string) ([]byte, error) {
	method := make([]any, len(e.Method))
	for i, m := range e.Method {
		method[i] = m
	}
	return crypto.CanonicalJSON(map[string]any{"tenant_id": e.TenantID, "correlation_id": e.CorrelationID, "actor": e.Actor, "confirmation_request_id": e.ConfirmationRequestID,
		"confirmation_id": e.ConfirmationID, "accepted": e.Accepted, "method": method, "authenticated_at": e.AuthenticatedAt, "channel": e.Channel, "binding_hash": e.BindingHash, "key_id": keyID})
}

// SignApprovalEvidence signs e under the signer's key: Ed25519 over crypto.ConfirmationApprovalLabel, a 0x00 byte and the JCS form of e with the key ID. The signer must be Trust's (Ed25519, a
// trust.ed25519.<N> key ID). A signer that fails gives no signature (fail closed).
func SignApprovalEvidence(ctx context.Context, s Signer, e ApprovalEvidence) (contracts.CommonV1Sig, error) {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return contracts.CommonV1Sig{}, errors.New("grants: approval evidence is signed by Trust's Ed25519 signer")
	}
	keyID := s.KeyID()
	canon, err := e.canonical(keyID)
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: canonical approval evidence: %w", err)
	}
	sig, err := s.Sign(ctx, crypto.SigningMessage(crypto.ConfirmationApprovalLabel, canon))
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: sign approval evidence: %w", err)
	}
	return contracts.CommonV1Sig{KeyId: keyID, Value: sig}, nil
}

// VerifyApprovalEvidence checks the signature of an approval's evidence: the key ID must be an ACTIVE key of Trust and the signature Ed25519 over the evidence's own label. Any failure is
// ErrSignature. A key that has since been retired is checked through platform/sigverify with PurposeReplay.
func (v *Verifier) VerifyApprovalEvidence(e ApprovalEvidence, sig contracts.CommonV1Sig) error {
	canon, err := e.canonical(sig.KeyId)
	if err != nil {
		return ErrSignature
	}
	return v.authorise(sigverify.ApprovalEvidenceV1, e.TenantID, sig, canon)
}
