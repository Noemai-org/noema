package grants

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// A confirmation request (confirmation-request.v1) is a Trust object (SoT §47.4, F-5: Trust signs grants and confirmations). SignConfirmationRequest and Verifier.VerifyConfirmationRequest are the
// same Signer and the same Verifier a grant uses, under the request's own domain label (crypto.ConfirmationRequestLabel), so a signature of a grant or a Decision Record is never a request's
// (SEC-21-1; REQ-SEC-005). The confirmation store does not keep the signature today (confirmation_request has no sig column, and CONFIRMATION_REQUESTED carries the binding hash, which the
// Record protects); where a request must travel as a signed document, these two functions are how it is signed and checked.

// SignConfirmationRequest returns the signature of a confirmation request under the signer's key: Ed25519 over the request's label, a 0x00 byte and the JCS form of the request without sig.
// The signer must be Trust's (Ed25519, a trust.ed25519.<N> key ID). It does not read r.Sig. A signer that fails gives no signature (fail closed).
func SignConfirmationRequest(ctx context.Context, s Signer, r contracts.ConfirmationRequestV1) (contracts.CommonV1Sig, error) {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return contracts.CommonV1Sig{}, errors.New("grants: a confirmation request is signed by Trust's Ed25519 signer")
	}
	canon, err := canonicalOf(r)
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: canonical confirmation request: %w", err)
	}
	sig, err := s.Sign(ctx, crypto.ConfirmationRequestSigningMessage(canon))
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: sign confirmation request: %w", err)
	}
	return contracts.CommonV1Sig{KeyId: s.KeyID(), Value: sig}, nil
}

// VerifyConfirmationRequest checks the signature of a confirmation request: the key ID must be an ACTIVE key of Trust, the signature Ed25519 over the request's label, a 0x00 byte and the JCS
// form of the request without sig, and the body must name the tenant it carries. Any failure is ErrSignature.
func (v *Verifier) VerifyConfirmationRequest(r contracts.ConfirmationRequestV1) error {
	canon, err := canonicalOf(r)
	if err != nil {
		return ErrSignature
	}
	return v.authorise(sigverify.ConfirmationRequestV1, string(r.TenantId), r.Sig, canon)
}
