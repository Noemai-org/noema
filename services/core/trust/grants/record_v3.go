package grants

import (
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// recordDomainV3 is the domain label of a Decision Record v3 signature (A942, A889). Each version has its own label, in the form of the one before: the
// signed bytes are the label, one 0x00 byte and the RFC 8785 form of the record without sig.value, with sig.key_id kept. A signature made under another
// version's label, v1 or v2, is never valid over the same document as v3, and the reverse holds. The nine optional members are bound when present
// because the whole record is under the canonical form.
const recordDomainV3 = "noema/decision-record/v3"

func policyVersionBoundV3(r contracts.DecisionRecordV3) bool {
	if r.PolicyVersion == nil {
		return r.Outcome != contracts.EnumsV1DecisionOutcomeALLOW && r.Outcome != contracts.EnumsV1DecisionOutcomeCONFIRM
	}
	return shapes["policy"].MatchString(*r.PolicyVersion)
}

func recordMessageV3(r contracts.DecisionRecordV3, keyID string) ([]byte, error) {
	if !strings.HasPrefix(string(r.SchemaVersion), "3.") {
		return nil, ErrRecordVersion
	}
	if r.IntentId == "" || r.CorrelationId == "" || !policyVersionBoundV3(r) || keyID == "" {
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
	msg := append([]byte(recordDomainV3), 0)
	return append(msg, body...), nil
}

// SignRecordV3 returns the signature of a Decision Record v3 under the signing key: HMAC-SHA-256 over the domain label "noema/decision-record/v3", one
// 0x00 byte and the JCS form of the record with sig.value removed and sig.key_id kept. Only contract major 3 is signed (ErrRecordVersion); a record
// missing a bound field, or with an empty window, is not (ErrRecordIncomplete). It does not read or change r.Sig.Value.
func (k *Keys) SignRecordV3(r contracts.DecisionRecordV3) (contracts.CommonV1Sig, error) {
	msg, err := recordMessageV3(r, k.signing)
	if err != nil {
		return contracts.CommonV1Sig{}, err
	}
	sig, err := k.ring.SignWith(k.signing, msg)
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("grants: sign decision record: %w", err)
	}
	return contracts.CommonV1Sig{KeyId: k.signing, Value: sig}, nil
}

// VerifyRecordV3 checks the signature of a Decision Record v3 under the key it names, which must be active. Any failure is ErrSignature, including a
// record of another major and a signature made under another version's label.
func (k *Keys) VerifyRecordV3(r contracts.DecisionRecordV3) error {
	msg, err := recordMessageV3(r, r.Sig.KeyId)
	if err != nil || !k.VerifyBytes(r.Sig, msg) {
		return ErrSignature
	}
	return nil
}

// VerifyRecordV3At is VerifyRecordV3, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies. The
// signature is checked first, so the window is never read from a document that was not signed.
func (k *Keys) VerifyRecordV3At(r contracts.DecisionRecordV3, now time.Time) error {
	if err := k.VerifyRecordV3(r); err != nil {
		return err
	}
	issued, err1 := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, err2 := time.Parse(time.RFC3339, string(r.ExpiresAt))
	if err1 != nil || err2 != nil || now.Before(issued) || !now.Before(expires) {
		return ErrRecordExpired
	}
	return nil
}
