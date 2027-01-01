package grants

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// A Decision Record v2 signature (rulings A5 and A13, 6 Nov 2026) is over crypto.DecisionRecordLabelV2, one 0x00 byte and the RFC 8785 form of the record without sig.value, so a record's
// signature can never be a grant's or a confirmation's. The sig.key_id stays in the signed bytes: a signature cannot be re-attributed to another key. Since SEC-20 it is an Ed25519
// signature under Trust's key (trust.ed25519.<N>); the HMAC records of earlier builds verify only in replay (SignedRecordV2 with platform/sigverify and PurposeReplay).

var (
	// ErrRecordVersion is returned when a record is not contract major 2: only v2 records are signed.
	ErrRecordVersion = errors.New("grants: only a decision-record major 2 is signed")
	// ErrRecordExpired is returned when a record is checked at a time outside its window: before issued_at or from expires_at on (ruling A13).
	ErrRecordExpired = errors.New("grants: the decision record is outside its window")
	// ErrRecordIncomplete is returned when a bound field is missing or malformed, or the record's window is empty (ruling A13: a record missing any
	// bound field is invalid, and is not signed).
	ErrRecordIncomplete = errors.New("grants: the decision record lacks a bound field or has an empty window")
)

// policyVersionBound reports whether the record's policy version is acceptable to sign (A13, A574, A577). It is a valid version for every outcome that rests on a policy, and it is null
// only for an outcome reached before the policy was evaluated: an ALLOW or a CONFIRM with no policy version is never signed.
func policyVersionBound(r contracts.DecisionRecordV2) bool {
	if r.PolicyVersion == nil {
		return r.Outcome != contracts.EnumsV1DecisionOutcomeALLOW && r.Outcome != contracts.EnumsV1DecisionOutcomeCONFIRM
	}
	return shapes["policy"].MatchString(*r.PolicyVersion)
}

// recordCanon is the JCS form of a Decision Record v2 with sig.key_id kept and sig.value removed: the bytes a label is put in front of. keyID is the key the signature names.
func recordCanon(r contracts.DecisionRecordV2, keyID string) ([]byte, error) {
	if !strings.HasPrefix(string(r.SchemaVersion), "2.") {
		return nil, ErrRecordVersion
	}
	if r.IntentId == "" || r.CorrelationId == "" || !policyVersionBound(r) || keyID == "" {
		return nil, ErrRecordIncomplete
	}
	issued, err1 := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, err2 := time.Parse(time.RFC3339, string(r.ExpiresAt))
	if err1 != nil || err2 != nil || !expires.After(issued) {
		return nil, ErrRecordIncomplete
	}
	r.Sig = contracts.CommonV1Sig{KeyId: keyID, Value: "-"} // the key_id is bound; the value is not part of what is signed
	body, err := canonicalWithSig(r)
	if err != nil {
		return nil, fmt.Errorf("grants: canonical decision record: %w", err)
	}
	return body, nil
}

// SignRecordV2 returns the signature of a Decision Record v2 under the signer's key: Ed25519 over the label noema/decision-record/v2, one 0x00 byte and the JCS form of the record with
// sig.value removed and sig.key_id kept, so the key is bound by the signature (ruling A13). The signer must be Trust's (Ed25519, a trust.ed25519.<N> key ID). It does not read or change
// r.Sig.Value, so signing a signed record gives the same value.
func SignRecordV2(ctx context.Context, s Signer, r contracts.DecisionRecordV2) (contracts.CommonV1Sig, error) {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return contracts.CommonV1Sig{}, errors.New("grants: a Decision Record is signed by Trust's Ed25519 signer")
	}
	body, err := recordCanon(r, s.KeyID())
	if err != nil {
		return contracts.CommonV1Sig{}, err
	}
	sig, err := s.Sign(ctx, crypto.SigningMessage(crypto.DecisionRecordLabelV2, body))
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: sign decision record: %w", err)
	}
	return contracts.CommonV1Sig{KeyId: s.KeyID(), Value: sig}, nil
}

// SignedRecordV2 is the record as platform/sigverify is given it: the kind, the tenant, the key and signature the record names and the canonical body with that key bound. Replay and audit
// tools verify old material with it (PurposeReplay); the live path verifies through Verifier.
func SignedRecordV2(r contracts.DecisionRecordV2) (sigverify.Signed, error) {
	body, err := recordCanon(r, r.Sig.KeyId)
	if err != nil {
		return sigverify.Signed{}, err
	}
	return sigverify.Signed{Kind: sigverify.DecisionRecordV2, Tenant: string(r.TenantId), KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: body}, nil
}

// BoundPolicy is the policy_id@version a record or a grant binds from a decision's basis, by the same rule as Issue (ruling D1): the exact policy named, the
// newest version of that policy only; with one policy in the basis it may be left empty.
func BoundPolicy(b decide.Basis, policyID string) (string, bool) {
	p, ok := boundPolicy(b, policyID)
	if !ok || !shapes["policy"].MatchString(p) {
		return "", false
	}
	return p, true
}
