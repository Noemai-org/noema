package grants

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// Verifier verifies what Trust signed (a grant, a Decision Record) under public keys only, through an Authoriser: it can authorise and can do nothing else. It has no replay purpose; the
// audit and replay tools read old material through platform/sigverify with PurposeReplay (SignedRecordV2 and SignedRecordV3 make the document they need).
type Verifier struct {
	auth sigverify.Authoriser
}

// ErrNoAuthoriser is returned for a Verifier made without an Authoriser.
var ErrNoAuthoriser = errors.New("grants: a verifier needs an authoriser")

// NewVerifier makes a Verifier over an Authoriser. A nil Authoriser (also a typed nil registry) is refused.
func NewVerifier(a sigverify.Authoriser) (*Verifier, error) {
	if reg, ok := a.(*sigverify.Registry); a == nil || (ok && reg == nil) {
		return nil, ErrNoAuthoriser
	}
	return &Verifier{auth: a}, nil
}

// VerifyGrant checks the signature of a decision-grant.v1: the key ID must be an ACTIVE key of Trust, the signature Ed25519 over the grant's label, a 0x00 byte and the JCS form of the grant
// without sig, and the body must name the tenant it carries. Any failure is ErrSignature.
func (v *Verifier) VerifyGrant(g contracts.DecisionGrantV1) error {
	canon, err := canonical(g)
	if err != nil {
		return ErrSignature
	}
	return v.authorise(sigverify.GrantV1, string(g.TenantId), g.Sig, canon)
}

// VerifyGrantV2 checks the signature of a decision-grant.v2. A body whose schema_version is not major 2, or whose signature is over the v1 label, is ErrSignature.
func (v *Verifier) VerifyGrantV2(g contracts.DecisionGrantV2) error {
	if !hasMajor(g.SchemaVersion, "2.") {
		return ErrSignature
	}
	canon, err := canonicalOf(g)
	if err != nil {
		return ErrSignature
	}
	return v.authorise(sigverify.GrantV2, string(g.TenantId), g.Sig, canon)
}

// VerifyRecord checks the signature of a Decision Record v2 under the key it names, which must be an ACTIVE key of Trust. Any failure is ErrSignature.
func (v *Verifier) VerifyRecord(r contracts.DecisionRecordV2) error {
	s, err := SignedRecordV2(r)
	if err != nil || v.auth == nil {
		return ErrSignature
	}
	if v.auth.Authorise(s) != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRecordAt is VerifyRecord, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies (the simulated clock; ruling A13). The
// signature is checked first: a tampered record is a signature failure whatever the time, so the window is never read from a document that was not signed.
func (v *Verifier) VerifyRecordAt(r contracts.DecisionRecordV2, now time.Time) error {
	if err := v.VerifyRecord(r); err != nil {
		return err
	}
	return recordWindow(string(r.IssuedAt), string(r.ExpiresAt), now)
}

// VerifyRecordV3 checks the signature of a Decision Record v3, including a record of another major (ErrSignature) and a signature made under another version's label.
func (v *Verifier) VerifyRecordV3(r contracts.DecisionRecordV3) error {
	s, err := SignedRecordV3(r)
	if err != nil || v.auth == nil {
		return ErrSignature
	}
	if v.auth.Authorise(s) != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRecordV3At is VerifyRecordV3, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies.
func (v *Verifier) VerifyRecordV3At(r contracts.DecisionRecordV3, now time.Time) error {
	if err := v.VerifyRecordV3(r); err != nil {
		return err
	}
	return recordWindow(string(r.IssuedAt), string(r.ExpiresAt), now)
}

// VerifyRecordV4 checks the signature of a Decision Record v4, including a record of another major (ErrSignature) and a signature made under another version's label.
func (v *Verifier) VerifyRecordV4(r contracts.DecisionRecordV4) error {
	s, err := SignedRecordV4(r)
	if err != nil || v.auth == nil {
		return ErrSignature
	}
	if v.auth.Authorise(s) != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRecordV4At is VerifyRecordV4, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies.
func (v *Verifier) VerifyRecordV4At(r contracts.DecisionRecordV4, now time.Time) error {
	if err := v.VerifyRecordV4(r); err != nil {
		return err
	}
	return recordWindow(string(r.IssuedAt), string(r.ExpiresAt), now)
}

// VerifyRecordV5 checks the signature of a Decision Record v5, including a record of another major (ErrSignature) and a signature made under another version's label.
func (v *Verifier) VerifyRecordV5(r contracts.DecisionRecordV5) error {
	s, err := SignedRecordV5(r)
	if err != nil || v.auth == nil {
		return ErrSignature
	}
	if v.auth.Authorise(s) != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRecordV5At is VerifyRecordV5, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies.
func (v *Verifier) VerifyRecordV5At(r contracts.DecisionRecordV5, now time.Time) error {
	if err := v.VerifyRecordV5(r); err != nil {
		return err
	}
	return recordWindow(string(r.IssuedAt), string(r.ExpiresAt), now)
}

// VerifyRecordV6 checks the signature of a Decision Record v6, including a record of another major (ErrSignature) and a signature made under another version's label.
func (v *Verifier) VerifyRecordV6(r contracts.DecisionRecordV6) error {
	s, err := SignedRecordV6(r)
	if err != nil || v.auth == nil {
		return ErrSignature
	}
	if v.auth.Authorise(s) != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRecordV6At is VerifyRecordV6, and also refuses the record before its issued_at and from its expires_at on, on the clock the caller supplies.
func (v *Verifier) VerifyRecordV6At(r contracts.DecisionRecordV6, now time.Time) error {
	if err := v.VerifyRecordV6(r); err != nil {
		return err
	}
	return recordWindow(string(r.IssuedAt), string(r.ExpiresAt), now)
}

func (v *Verifier) authorise(kind sigverify.Kind, tenant string, sig contracts.CommonV1Sig, canon []byte) error {
	if v == nil || v.auth == nil {
		return ErrSignature
	}
	if err := v.auth.Authorise(sigverify.Signed{Kind: kind, Tenant: tenant, KeyID: sig.KeyId, Value: sig.Value, Canon: canon}); err != nil {
		return ErrSignature
	}
	return nil
}

func hasMajor(schemaVersion, prefix string) bool {
	return len(schemaVersion) >= len(prefix) && schemaVersion[:len(prefix)] == prefix
}

func recordWindow(issuedAt, expiresAt string, now time.Time) error {
	issued, err1 := time.Parse(time.RFC3339, issuedAt)
	expires, err2 := time.Parse(time.RFC3339, expiresAt)
	if err1 != nil || err2 != nil || now.Before(issued) || !now.Before(expires) {
		return ErrRecordExpired
	}
	return nil
}
