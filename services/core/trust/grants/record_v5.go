package grants

import (
	"context"
<<<<<<< HEAD
	"encoding/json"
=======
>>>>>>> origin/main
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
<<<<<<< HEAD
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// A Decision Record v5 (A2130, A2016; AGENT-15) is decision-record.v3 with one change, the form of `sig`: the signature is over crypto.DigestSigningMessage(crypto.DecisionRecordLabelV3, body), where
// body is the RFC 8785 form of the record with sig.value removed and sig.key_id kept (the key is bound, as in every earlier version). The message is of fixed size however large the record is, so a key
// service whose limit is smaller than the largest record the contract allows can sign it. The writer's record is a v2 record; major 5 carries every member of it, so a v5 record is built as the v2 record
// of the same decision, carried over member for member.

const recordSchemaV5 = "5.0"

// SignedRecord is a Decision Record signed in the form the active signer needs. Exactly one member is set.
type SignedRecord struct {
	V2 *contracts.DecisionRecordV2
	V5 *contracts.DecisionRecordV5
}

// RecordV5Of carries a Decision Record v2 over to major 5: the same members, the new version, no signature value. ErrRecordVersion for a record that is not major 2. The strict read of the generated v5 type
// refuses anything the contract does not define.
func RecordV5Of(r contracts.DecisionRecordV2) (contracts.DecisionRecordV5, error) {
	if !strings.HasPrefix(string(r.SchemaVersion), "2.") {
		return contracts.DecisionRecordV5{}, ErrRecordVersion
	}
	r.SchemaVersion = recordSchemaV5
	raw, err := json.Marshal(r)
	if err != nil {
		return contracts.DecisionRecordV5{}, fmt.Errorf("grants: decision record v5: %w", err)
	}
	var out contracts.DecisionRecordV5
	if err := out.UnmarshalJSON(raw); err != nil {
		return contracts.DecisionRecordV5{}, fmt.Errorf("grants: decision record v5: %w", err)
	}
	return out, nil
}

func policyVersionBoundV5(r contracts.DecisionRecordV5) bool {
	if r.PolicyVersion == nil {
		return r.Outcome != contracts.EnumsV3DecisionOutcomeALLOW && r.Outcome != contracts.EnumsV3DecisionOutcomeCONFIRM
=======
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// A Decision Record v5 signature (TRU-14, A2381 and A2410, from v4) is over crypto.DecisionRecordLabelV5, one 0x00 byte and the RFC 8785 form of the record without sig.value, with sig.key_id kept. Each version has
// its own label, in the form of the one before: a signature made under another version's label, v1 or v2, is never valid over the same document as v4, and the reverse holds. The nine optional
// members are bound when present because the whole record is under the canonical form. It is signed with the same Trust key as every other object Trust signs (SoT §47.4).

func policyVersionBoundV5(r contracts.DecisionRecordV5) bool {
	if r.PolicyVersion == nil {
		return r.Outcome != contracts.EnumsV7DecisionOutcomeALLOW && r.Outcome != contracts.EnumsV7DecisionOutcomeCONFIRM
>>>>>>> origin/main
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
<<<<<<< HEAD
	r.Sig = contracts.CommonV3Sig{KeyId: keyID, Value: "-"} // the key_id is bound; the value is not part of what is signed
=======
	r.Sig = contracts.CommonV2Sig{KeyId: keyID, Value: "-"} // the key_id is bound; the value is not part of what is signed
>>>>>>> origin/main
	body, err := canonicalWithSig(r)
	if err != nil {
		return nil, fmt.Errorf("grants: canonical decision record: %w", err)
	}
	return body, nil
}

<<<<<<< HEAD
// SignRecordV5 returns the signature of a Decision Record v5 under the signer's key: Ed25519 over the digest message of the label noema/decision-record/v3 and the JCS form of the record with sig.value
// removed and sig.key_id kept. Only contract major 5 is signed (ErrRecordVersion); a record missing a bound field, or with an empty window, is not (ErrRecordIncomplete). The signer must be Trust's.
// It does not read or change r.Sig.Value.
func SignRecordV5(ctx context.Context, s Signer, r contracts.DecisionRecordV5) (contracts.CommonV3Sig, error) {
	if s == nil || !IsTrustKeyID(s.KeyID()) || s.Algorithm() != AlgorithmEd25519 {
		return contracts.CommonV3Sig{}, errors.New("grants: a Decision Record is signed by Trust's Ed25519 signer")
	}
	body, err := recordCanonV5(r, s.KeyID())
	if err != nil {
		return contracts.CommonV3Sig{}, err
	}
	sig, err := s.Sign(ctx, crypto.DigestSigningMessage(crypto.DecisionRecordLabelV3, body))
	if err != nil {
		return contracts.CommonV3Sig{}, fmt.Errorf("grants: sign decision record: %w", err)
	}
	return contracts.CommonV3Sig{KeyId: s.KeyID(), Value: sig}, nil
=======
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
>>>>>>> origin/main
}

// SignedRecordV5 is SignedRecordV2 for a Decision Record v5.
func SignedRecordV5(r contracts.DecisionRecordV5) (sigverify.Signed, error) {
	body, err := recordCanonV5(r, r.Sig.KeyId)
	if err != nil {
		return sigverify.Signed{}, err
	}
<<<<<<< HEAD
	return sigverify.Signed{Kind: sigverify.DecisionRecordV3Digest, Tenant: string(r.TenantId), KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: body}, nil
}

// SignRecordFor signs a Decision Record in the form the ACTIVE signer needs (platform/signer.DigestFormFor): a decision-record.v5 for a managed signer, or one whose limit the full-form message would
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
		v5, err := RecordV5Of(r)
		if err != nil {
			return SignedRecord{}, err
		}
		if v5.Sig, err = SignRecordV5(ctx, s, v5); err != nil {
			return SignedRecord{}, err
		}
		return SignedRecord{V5: &v5}, nil
	}
	sig, err := SignRecordV2(ctx, s, r)
	if err != nil {
		return SignedRecord{}, err
	}
	r.Sig = sig
	return SignedRecord{V2: &r}, nil
}

// VerifyRecordV5 checks the signature of a Decision Record v5: the key must be an ACTIVE key of Trust, the signature Ed25519 over the digest message of the record's canonical form with sig.key_id kept,
// and the body must name the tenant it carries. A record of another major, and a signature over the full form, are ErrSignature.
func (v *Verifier) VerifyRecordV5(r contracts.DecisionRecordV5) error {
	if kind, ok := sigverify.KindForVersion(sigverify.FamilyDecisionRecord, r.SchemaVersion); !ok || kind != sigverify.DecisionRecordV3Digest {
		return ErrSignature
	}
	s, err := SignedRecordV5(r)
	if err != nil || v.auth == nil {
		return ErrSignature
	}
	if v.auth.Authorise(s) != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRecordV5At is VerifyRecordV5, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies. The signature is checked first.
func (v *Verifier) VerifyRecordV5At(r contracts.DecisionRecordV5, now time.Time) error {
	if err := v.VerifyRecordV5(r); err != nil {
		return err
	}
	return recordWindow(string(r.IssuedAt), string(r.ExpiresAt), now)
=======
	return sigverify.Signed{Kind: sigverify.DecisionRecordV5, Tenant: string(r.TenantId), KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: body}, nil
>>>>>>> origin/main
}
