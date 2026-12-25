package grants

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// A Decision Record v4 (A2130, A2016; AGENT-15) is decision-record.v3 with one change, the form of `sig`: the signature is over crypto.DigestSigningMessage(crypto.DecisionRecordLabelV3, body), where
// body is the RFC 8785 form of the record with sig.value removed and sig.key_id kept (the key is bound, as in every earlier version). The message is of fixed size however large the record is, so a key
// service whose limit is smaller than the largest record the contract allows can sign it. The writer's record is a v2 record; major 4 carries every member of it, so a v4 record is built as the v2 record
// of the same decision, carried over member for member.

const recordSchemaV4 = "4.0"

// SignedRecord is a Decision Record signed in the form the active signer needs. Exactly one member is set.
type SignedRecord struct {
	V2 *contracts.DecisionRecordV2
	V4 *contracts.DecisionRecordV4
}

// RecordV4Of carries a Decision Record v2 over to major 4: the same members, the new version, no signature value. ErrRecordVersion for a record that is not major 2. The strict read of the generated v4 type
// refuses anything the contract does not define.
func RecordV4Of(r contracts.DecisionRecordV2) (contracts.DecisionRecordV4, error) {
	if !strings.HasPrefix(string(r.SchemaVersion), "2.") {
		return contracts.DecisionRecordV4{}, ErrRecordVersion
	}
	r.SchemaVersion = recordSchemaV4
	raw, err := json.Marshal(r)
	if err != nil {
		return contracts.DecisionRecordV4{}, fmt.Errorf("grants: decision record v4: %w", err)
	}
	var out contracts.DecisionRecordV4
	if err := out.UnmarshalJSON(raw); err != nil {
		return contracts.DecisionRecordV4{}, fmt.Errorf("grants: decision record v4: %w", err)
	}
	return out, nil
}

func policyVersionBoundV4(r contracts.DecisionRecordV4) bool {
	if r.PolicyVersion == nil {
		return r.Outcome != contracts.EnumsV3DecisionOutcomeALLOW && r.Outcome != contracts.EnumsV3DecisionOutcomeCONFIRM
	}
	return shapes["policy"].MatchString(*r.PolicyVersion)
}

func recordCanonV4(r contracts.DecisionRecordV4, keyID string) ([]byte, error) {
	if !strings.HasPrefix(string(r.SchemaVersion), "4.") {
		return nil, ErrRecordVersion
	}
	if r.IntentId == "" || r.CorrelationId == "" || !policyVersionBoundV4(r) || keyID == "" {
		return nil, ErrRecordIncomplete
	}
	issued, err1 := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, err2 := time.Parse(time.RFC3339, string(r.ExpiresAt))
	if err1 != nil || err2 != nil || !expires.After(issued) {
		return nil, ErrRecordIncomplete
	}
	r.Sig = contracts.CommonV3Sig{KeyId: keyID, Value: "-"} // the key_id is bound; the value is not part of what is signed
	body, err := canonicalWithSig(r)
	if err != nil {
		return nil, fmt.Errorf("grants: canonical decision record: %w", err)
	}
	return body, nil
}

// SignRecordV4 returns the signature of a Decision Record v4 under the signer's key: Ed25519 over the digest message of the label noema/decision-record/v3 and the JCS form of the record with sig.value
// removed and sig.key_id kept. Only contract major 4 is signed (ErrRecordVersion); a record missing a bound field, or with an empty window, is not (ErrRecordIncomplete). The signer must be Trust's.
// It does not read or change r.Sig.Value.
func SignRecordV4(ctx context.Context, s Signer, r contracts.DecisionRecordV4) (contracts.CommonV3Sig, error) {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return contracts.CommonV3Sig{}, errors.New("grants: a Decision Record is signed by Trust's Ed25519 signer")
	}
	body, err := recordCanonV4(r, s.KeyID())
	if err != nil {
		return contracts.CommonV3Sig{}, err
	}
	sig, err := s.Sign(ctx, crypto.DigestSigningMessage(crypto.DecisionRecordLabelV3, body))
	if err != nil {
		return contracts.CommonV3Sig{}, fmt.Errorf("grants: sign decision record: %w", err)
	}
	return contracts.CommonV3Sig{KeyId: s.KeyID(), Value: sig}, nil
}

// SignedRecordV4 is SignedRecordV2 for a Decision Record v4.
func SignedRecordV4(r contracts.DecisionRecordV4) (sigverify.Signed, error) {
	body, err := recordCanonV4(r, r.Sig.KeyId)
	if err != nil {
		return sigverify.Signed{}, err
	}
	return sigverify.Signed{Kind: sigverify.DecisionRecordV3Digest, Tenant: string(r.TenantId), KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: body}, nil
}

// SignRecordFor signs a Decision Record in the form the ACTIVE signer needs (platform/signer.DigestFormFor): a decision-record.v4 for a managed signer, or one whose limit the full-form message would
// exceed; the v2 record otherwise. The result carries the signature. A record that cannot be signed (ErrRecordVersion, ErrRecordIncomplete) is not signed in either form.
func SignRecordFor(ctx context.Context, s Signer, r contracts.DecisionRecordV2) (SignedRecord, error) {
	if err := ctx.Err(); err != nil {
		return SignedRecord{}, fmt.Errorf("grants: no signature: %w", err)
	}
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return SignedRecord{}, errors.New("grants: a Decision Record is signed by Trust's Ed25519 signer")
	}
	body, err := recordCanon(r, s.KeyID())
	if err != nil {
		return SignedRecord{}, err
	}
	if signer.DigestFormFor(s, len(crypto.SigningMessage(crypto.DecisionRecordLabelV2, body))) {
		v4, err := RecordV4Of(r)
		if err != nil {
			return SignedRecord{}, err
		}
		if v4.Sig, err = SignRecordV4(ctx, s, v4); err != nil {
			return SignedRecord{}, err
		}
		return SignedRecord{V4: &v4}, nil
	}
	sig, err := SignRecordV2(ctx, s, r)
	if err != nil {
		return SignedRecord{}, err
	}
	r.Sig = sig
	return SignedRecord{V2: &r}, nil
}

// VerifyRecordV4 checks the signature of a Decision Record v4: the key must be an ACTIVE key of Trust, the signature Ed25519 over the digest message of the record's canonical form with sig.key_id kept,
// and the body must name the tenant it carries. A record of another major, and a signature over the full form, are ErrSignature.
func (v *Verifier) VerifyRecordV4(r contracts.DecisionRecordV4) error {
	if kind, ok := sigverify.KindForVersion(sigverify.FamilyDecisionRecord, r.SchemaVersion); !ok || kind != sigverify.DecisionRecordV3Digest {
		return ErrSignature
	}
	s, err := SignedRecordV4(r)
	if err != nil || v.auth == nil {
		return ErrSignature
	}
	if v.auth.Authorise(s) != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRecordV4At is VerifyRecordV4, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies. The signature is checked first.
func (v *Verifier) VerifyRecordV4At(r contracts.DecisionRecordV4, now time.Time) error {
	if err := v.VerifyRecordV4(r); err != nil {
		return err
	}
	return recordWindow(string(r.IssuedAt), string(r.ExpiresAt), now)
}
