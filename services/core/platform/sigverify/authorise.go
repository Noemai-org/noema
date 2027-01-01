package sigverify

import "errors"

// IdentityTrust is the signing identity of grants, confirmation requests and Decision Records: their keys are trust.ed25519.<N> (SoT §47.4).
const IdentityTrust = "trust"

// IdentityQualification is the signing identity of connector qualification records: their keys are qualification.ed25519.<N> (A2010). Only this identity signs the kind.
const IdentityQualification = "qualification"

// ErrIdentity is returned when a key of one identity signs a kind that belongs to another: only Trust signs grants, confirmation requests and Decision Records (SoT §47.4).
var ErrIdentity = errors.New("sigverify: the key's identity may not sign this kind")

// DecisionRecordV2 and DecisionRecordV3 are the Decision Record kinds Trust signs. The key_id stays inside the signed body (A13), so a caller passes the canonical form with sig.key_id
// kept and sig.value removed.
const (
	DecisionRecordV2 Kind = "noema/decision-record/v2"
	DecisionRecordV3 Kind = "noema/decision-record/v3"
	DecisionRecordV4 Kind = "noema/decision-record/v4"
)

// Authoriser is what the live path holds: it can verify to authorise or dispatch and can do nothing else. It has no replay purpose, no signing function and no path to a private key.
type Authoriser interface {
	Authorise(s Signed) error
}

// Authorise verifies s for the live path (PurposeAuthorise): an Ed25519 key that is ACTIVE, of the identity the kind belongs to, over the tenant the caller expects.
func (r *Registry) Authorise(s Signed) error { return r.Verify(PurposeAuthorise, s) }
