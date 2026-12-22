package grants

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// AlgorithmEd25519 is how Trust signs (SoT §47.4, F-5).
const AlgorithmEd25519 = "ed25519"

// IsTrustKeyID reports whether id is a key ID of Trust's signing identity: trust.ed25519.<N>.
func IsTrustKeyID(id string) bool { return false }

var errNotBuilt = errors.New("grants: not built")

// Verifier verifies Trust's signed material under public keys only.
type Verifier struct{}

// NewVerifier makes a Verifier over an Authoriser.
func NewVerifier(a sigverify.Authoriser) (*Verifier, error) { return nil, errNotBuilt }

// VerifyGrant checks the signature of a decision-grant.v1.
func (v *Verifier) VerifyGrant(g contracts.DecisionGrantV1) error { return errNotBuilt }

// VerifyGrantV2 checks the signature of a decision-grant.v2.
func (v *Verifier) VerifyGrantV2(g contracts.DecisionGrantV2) error { return errNotBuilt }

// VerifyRecord checks the signature of a Decision Record v2.
func (v *Verifier) VerifyRecord(r contracts.DecisionRecordV2) error { return errNotBuilt }

// VerifyRecordAt is VerifyRecord and also checks the record's window.
func (v *Verifier) VerifyRecordAt(r contracts.DecisionRecordV2, now time.Time) error {
	return errNotBuilt
}

// VerifyRecordV3 checks the signature of a Decision Record v3.
func (v *Verifier) VerifyRecordV3(r contracts.DecisionRecordV3) error { return errNotBuilt }

// VerifyRecordV3At is VerifyRecordV3 and also checks the record's window.
func (v *Verifier) VerifyRecordV3At(r contracts.DecisionRecordV3, now time.Time) error {
	return errNotBuilt
}

// SignRecordV2 signs a Decision Record v2 under the signer's key.
func SignRecordV2(s Signer, r contracts.DecisionRecordV2) (contracts.CommonV1Sig, error) {
	return contracts.CommonV1Sig{}, errNotBuilt
}

// SignRecordV3 signs a Decision Record v3 under the signer's key.
func SignRecordV3(s Signer, r contracts.DecisionRecordV3) (contracts.CommonV1Sig, error) {
	return contracts.CommonV1Sig{}, errNotBuilt
}

// SignedRecordV2 is the record as the version-aware verifier is given it, for replay and audit.
func SignedRecordV2(r contracts.DecisionRecordV2) (sigverify.Signed, error) {
	return sigverify.Signed{}, errNotBuilt
}

// SignedRecordV3 is SignedRecordV2 for a Decision Record v3.
func SignedRecordV3(r contracts.DecisionRecordV3) (sigverify.Signed, error) {
	return sigverify.Signed{}, errNotBuilt
}
