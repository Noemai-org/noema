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
)

// A Decision Record v5 signature (TRU-14, A2381 and A2410, from v4) is over crypto.DecisionRecordLabelV5, one 0x00 byte and the RFC 8785 form of the record without sig.value, with sig.key_id kept. Each version has
// its own label, in the form of the one before: a signature made under another version's label, v1 or v2, is never valid over the same document as v4, and the reverse holds. The nine optional
// members are bound when present because the whole record is under the canonical form. It is signed with the same Trust key as every other object Trust signs (SoT §47.4).

func policyVersionBoundV5(r contracts.DecisionRecordV5) bool {
	if r.PolicyVersion == nil {
		return r.Outcome != contracts.EnumsV7DecisionOutcomeALLOW && r.Outcome != contracts.EnumsV7DecisionOutcomeCONFIRM
	}
	return shapes["policy"].MatchString(*r.PolicyVersion)
}

func recordCanonV5(r contracts.DecisionRecordV5, keyID string) ([]byte, error) {
	if !strings.HasPrefix(string(r.SchemaVersion), "5.") {
		return nil, ErrRecordVersion
	}
	if r.IntentId == "" || r.CorrelationId == "" || !policyVersionBoundV5(r) || keyID == "" {
		return nil, ErrRecordIncomplete
	}
	issued, err1 := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, err2 := time.Parse(time.RFC3339, string(r.ExpiresAt))
	if err1 != nil || err2 != nil || !expires.After(issued) {
		return nil, ErrRecordIncomplete
	}
	r.Sig = contracts.CommonV2Sig{KeyId: keyID, Value: "-"} // the key_id is bound; the value is not part of what is signed
	body, err := canonicalWithSig(r)
	if err != nil {
		return nil, fmt.Errorf("grants: canonical decision record: %w", err)
	}
	return body, nil
}

// SignRecordV5 returns the signature of a Decision Record v5 under the signer's key: Ed25519 over the label noema/decision-record/v5, one 0x00 byte and the JCS form of the record with
// sig.value removed and sig.key_id kept. Only contract major 5 is signed (ErrRecordVersion); a record missing a bound field, or with an empty window, is not (ErrRecordIncomplete). It does
// not read or change r.Sig.Value.
func SignRecordV5(ctx context.Context, s Signer, r contracts.DecisionRecordV5) (contracts.CommonV1Sig, error) {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return contracts.CommonV1Sig{}, errors.New("grants: a Decision Record is signed by Trust's Ed25519 signer")
	}
	body, err := recordCanonV5(r, s.KeyID())
	if err != nil {
		return contracts.CommonV1Sig{}, err
	}
	sig, err := s.Sign(ctx, crypto.SigningMessage(crypto.DecisionRecordLabelV5, body))
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: sign decision record: %w", err)
	}
	return contracts.CommonV1Sig{KeyId: s.KeyID(), Value: sig}, nil
}

// SignedRecordV5 is SignedRecordV2 for a Decision Record v5.
func SignedRecordV5(r contracts.DecisionRecordV5) (sigverify.Signed, error) {
	body, err := recordCanonV5(r, r.Sig.KeyId)
	if err != nil {
		return sigverify.Signed{}, err
	}
	return sigverify.Signed{Kind: sigverify.DecisionRecordV5, Tenant: string(r.TenantId), KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: body}, nil
}
