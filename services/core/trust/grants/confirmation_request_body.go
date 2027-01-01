package grants

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// What the confirmation store keeps of Trust's signature on a request (A2276; SoT §47.4, F-5; REQ-SEC-005). The request row is immutable and its expiry is the database's clock, so Trust signs the
// request's body at the one moment it writes the row: the members an approver acts on and a grant is spent against. The body is not a document of /contracts (nothing travels as one; the store
// keeps the signature in two columns), so it is a type here, with a kind member that no other signed document has. It is signed under the request's own label (crypto.ConfirmationRequestLabel)
// by Trust's Ed25519 key, the same Signer and Verifier as a grant, so a signature of a grant, a Decision Record or a whole confirmation-request.v1 document never stands in for it.

// ConfirmationRequestBodyKind is the kind member of the signed body.
const ConfirmationRequestBodyKind = "confirmation-request-body/v1"

// ConfirmationRequestBody is what Trust signs for a confirmation request. PrincipalID, RequesterID and IntentID are the request row's own (SR, A2276): the requester drives the self-approval rule
// (INV-25) and the principal and intent say whose action the request is for, so a row whose columns were changed no longer verifies. ApprovalPacketHash is empty for a request made with no packet (it is still signed: removing a packet is a change).
type ConfirmationRequestBody struct {
	TenantID              string
	PrincipalID           string
	RequesterID           string
	IntentID              string
	ConfirmationRequestID string
	BindingHash           string
	ApprovalPacketHash    string
	CapabilityID          string
	ApproverRequirement   string
	// ExpiresAt is RequestExpiry of the stored expiry: a fixed-width UTC form at the microsecond precision the database keeps.
	ExpiresAt string
}

// signedBody is the JCS form's source: the members, with the kind, and the sig object canonicalOf drops.
type signedBody struct {
	Kind                  string                `json:"kind"`
	TenantID              string                `json:"tenant_id"`
	PrincipalID           string                `json:"principal_id"`
	RequesterID           string                `json:"requester_id"`
	IntentID              string                `json:"intent_id"`
	ConfirmationRequestID string                `json:"confirmation_request_id"`
	BindingHash           string                `json:"binding_hash"`
	ApprovalPacketHash    string                `json:"approval_packet_hash"`
	CapabilityID          string                `json:"capability_id"`
	ApproverRequirement   string                `json:"approver_requirement"`
	ExpiresAt             string                `json:"expires_at"`
	Sig                   contracts.CommonV1Sig `json:"sig"`
}

// RequestExpiry is the one form of a request's expiry in the signed body: UTC, six fractional digits, a Z. The database keeps timestamptz at the microsecond, so the form that is signed at
// the write and the form that is rebuilt at a read are the same text.
func RequestExpiry(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000Z") }

func (b ConfirmationRequestBody) canonical() ([]byte, error) {
	if b.TenantID == "" || b.PrincipalID == "" || b.RequesterID == "" || b.IntentID == "" || b.ConfirmationRequestID == "" || b.BindingHash == "" || b.CapabilityID == "" || b.ApproverRequirement == "" || b.ExpiresAt == "" {
		return nil, errors.New("grants: a confirmation request body names its tenant, principal, requester, intent, request, binding, capability, requirement and expiry")
	}
	return canonicalOf(signedBody{Kind: ConfirmationRequestBodyKind, TenantID: b.TenantID, PrincipalID: b.PrincipalID, RequesterID: b.RequesterID, IntentID: b.IntentID, ConfirmationRequestID: b.ConfirmationRequestID, BindingHash: b.BindingHash,
		ApprovalPacketHash: b.ApprovalPacketHash, CapabilityID: b.CapabilityID, ApproverRequirement: b.ApproverRequirement, ExpiresAt: b.ExpiresAt})
}

// SignConfirmationRequestBody signs a request's body under the signer's key: Ed25519 over the request label, a 0x00 byte and the JCS form of the body. The signer must be Trust's Ed25519
// signer. A body that is incomplete, or a signer that fails, gives no signature (fail closed).
func SignConfirmationRequestBody(ctx context.Context, s Signer, b ConfirmationRequestBody) (contracts.CommonV1Sig, error) {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return contracts.CommonV1Sig{}, errors.New("grants: a confirmation request is signed by Trust's Ed25519 signer")
	}
	canon, err := b.canonical()
	if err != nil {
		return contracts.CommonV1Sig{}, err
	}
	sig, err := s.Sign(ctx, crypto.ConfirmationRequestSigningMessage(canon))
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: sign confirmation request body: %w", err)
	}
	return contracts.CommonV1Sig{KeyId: s.KeyID(), Value: sig}, nil
}

// VerifyConfirmationRequestBody checks a body against the signature the store kept: the key ID must be an ACTIVE key of Trust (a key rotated out since still verifies while it is active; the key ID
// is stored so that it can be found), the signature Ed25519 over the body's JCS form. A missing signature, an unknown or inactive key, another kind's signature and any changed member are ErrSignature.
func (v *Verifier) VerifyConfirmationRequestBody(b ConfirmationRequestBody, sig contracts.CommonV1Sig) error {
	canon, err := b.canonical()
	if err != nil {
		return ErrSignature
	}
	return v.authorise(sigverify.ConfirmationRequestV1, b.TenantID, sig, canon)
}
