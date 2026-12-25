package grants

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// confirmation-request.v2 (A2130, A2016; AGENT-15) is confirmation-request.v1 with one change, the form of `sig`: the signature is over crypto.DigestSigningMessage(crypto.ConfirmationRequestLabel,
// canon), a message of fixed size however large the display is, so a key service whose limit is smaller than the largest request the contract allows can sign it. Every member is v1's. A v1 request
// is never re-signed and verifies as it always did.

const confirmationRequestSchemaV2 = "2.0"

// SignedConfirmationRequest is a confirmation request signed in the form the active signer needs. Exactly one member is set.
type SignedConfirmationRequest struct {
	V1 *contracts.ConfirmationRequestV1
	V2 *contracts.ConfirmationRequestV2
}

// ConfirmationRequestV2Of carries a v1 request over to major 2: the same members, the new version, no signature. The strict read of the generated v2 type refuses anything the contract does not define.
func ConfirmationRequestV2Of(r contracts.ConfirmationRequestV1) (contracts.ConfirmationRequestV2, error) {
	r.SchemaVersion = confirmationRequestSchemaV2
	r.Sig = contracts.CommonV1Sig{}
	raw, err := json.Marshal(r)
	if err != nil {
		return contracts.ConfirmationRequestV2{}, err
	}
	var out contracts.ConfirmationRequestV2
	if err := out.UnmarshalJSON(raw); err != nil {
		return contracts.ConfirmationRequestV2{}, err
	}
	return out, nil
}

func checkTrustSigner(s Signer) error {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return errors.New("grants: a confirmation request is signed by Trust's Ed25519 signer")
	}
	return nil
}

// SignConfirmationRequestV2 returns the signature of a confirmation-request.v2 under the signer's key: Ed25519 over the digest message of the request's label and the JCS form of the request without
// sig. The signer must be Trust's (Ed25519, a trust.ed25519.<N> key ID). It does not read r.Sig. A signer that fails gives no signature (fail closed).
func SignConfirmationRequestV2(ctx context.Context, s Signer, r contracts.ConfirmationRequestV2) (contracts.CommonV3Sig, error) {
	if err := checkTrustSigner(s); err != nil {
		return contracts.CommonV3Sig{}, err
	}
	canon, err := canonicalOf(r)
	if err != nil {
		return contracts.CommonV3Sig{}, fmt.Errorf("grants: canonical confirmation request: %w", err)
	}
	sig, err := s.Sign(ctx, crypto.DigestSigningMessage(crypto.ConfirmationRequestLabel, canon))
	if err != nil {
		return contracts.CommonV3Sig{}, fmt.Errorf("grants: sign confirmation request: %w", err)
	}
	return contracts.CommonV3Sig{KeyId: s.KeyID(), Value: sig}, nil
}

// SignConfirmationRequestFor signs a request in the form the ACTIVE signer needs (platform/signer.DigestFormFor): a confirmation-request.v2 for a managed signer, or one whose limit the full-form message
// would exceed; the v1 request otherwise. The result carries the signature. Nothing but the signer and the size of the message decides.
func SignConfirmationRequestFor(ctx context.Context, s Signer, r contracts.ConfirmationRequestV1) (SignedConfirmationRequest, error) {
	if err := ctx.Err(); err != nil {
		return SignedConfirmationRequest{}, fmt.Errorf("grants: no signature: %w", err)
	}
	if err := checkTrustSigner(s); err != nil {
		return SignedConfirmationRequest{}, err
	}
	fullLen := 0
	if _, ok := s.(signer.Limited); ok && !signer.IsManaged(s) {
		canon, err := canonicalOf(r)
		if err != nil {
			return SignedConfirmationRequest{}, fmt.Errorf("grants: canonical confirmation request: %w", err)
		}
		fullLen = len(crypto.ConfirmationRequestSigningMessage(canon))
	}
	if signer.DigestFormFor(s, fullLen) {
		v2, err := ConfirmationRequestV2Of(r)
		if err != nil {
			return SignedConfirmationRequest{}, fmt.Errorf("grants: confirmation request v2: %w", err)
		}
		if v2.Sig, err = SignConfirmationRequestV2(ctx, s, v2); err != nil {
			return SignedConfirmationRequest{}, err
		}
		return SignedConfirmationRequest{V2: &v2}, nil
	}
	sig, err := SignConfirmationRequest(ctx, s, r)
	if err != nil {
		return SignedConfirmationRequest{}, err
	}
	r.Sig = sig
	return SignedConfirmationRequest{V1: &r}, nil
}

// VerifyConfirmationRequestV2 checks the signature of a confirmation-request.v2: the key ID must be an ACTIVE key of Trust, the signature Ed25519 over the digest message of the request's canonical form
// without sig, and the body must name the tenant it carries. The version must be major 2 exactly (digits, a dot, digits); a signature over the full form never verifies here. Any failure is ErrSignature.
func (v *Verifier) VerifyConfirmationRequestV2(r contracts.ConfirmationRequestV2) error {
	kind, ok := sigverify.KindForVersion(sigverify.FamilyConfirmationRequest, r.SchemaVersion)
	if !ok || kind != sigverify.ConfirmationRequestV1Digest || !hasMajor(r.SchemaVersion, "2.") {
		return ErrSignature
	}
	canon, err := canonicalOf(r)
	if err != nil {
		return ErrSignature
	}
	return v.authorise(kind, string(r.TenantId), contracts.CommonV1Sig(r.Sig), canon)
}
