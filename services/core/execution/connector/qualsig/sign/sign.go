// Package sign signs a connector qualification record (A1024, A2010; REQ-OPS-006, REQ-SEC-005; INV-34). Only the ops/admin path imports it: records are signed through that path and nowhere else, so
// the bench runner, the model service, and the core's own Execution and Trust never sign one (a test pins the importers and the places the key settings may be named). The verifying half is the parent
// package, which holds the public keys only and cannot sign.
//
// The signature is Ed25519 (A2010) through the one signing path, execution/signing.SignWith, over the one platform/signer.Signer interface: a ring of key files and a key service are two
// implementations of it. The tag is signing.QualificationTag, the signer must be a key `qualification.ed25519.<N>` (the identity `qualification` alone owns the tag), and the signed body is the record
// without its sig member and with the tenant it is stored for (qualsig.Canonical). A Signer that errors, is slow past the caller's deadline or returns a signature that does not verify under its own
// public key signs nothing: no record leaves this package that the verifier would refuse (INV-03).
//
// May import: the standard library, internal/contracts, execution/signing, platform/crypto, platform/signer, platform/sigverify and qualsig. Must never: be imported outside cmd/ops; load a key;
// print or return a key.
package sign

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// EnvKeyDir names the directory of the private key files `qualification.ed25519.<N>.key` that the ops process loads (A1024, A2010). It has no default, and no process but ops names it.
const EnvKeyDir = "NOEMA_QUALIFICATION_KEY_DIR"

var (
	// ErrRecord is a record that has no signed form (another contract major, no tenant) or that could not be signed.
	ErrRecord = errors.New("sign: the qualification record cannot be signed")
	// ErrSigner is a Signer that cannot be used for qualification records.
	ErrSigner = errors.New("sign: the signer cannot sign qualification records")
)

// Signer signs under one key of the identity `qualification`.
type Signer struct {
	s   signer.Signer
	own *sigverify.Registry
}

// New makes a Signer of s, whose key must be `qualification.ed25519.<N>` over the public key pub. The public half is what every signature is checked against before it is returned: a signer that lies
// (a wrong key under this key ID, another message) gives no record.
func New(s signer.Signer, pub ed25519.PublicKey) (*Signer, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: no signer", ErrSigner)
	}
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: s.KeyID(), Algorithm: sigverify.Ed25519, Public: pub, Status: sigverify.StatusActive}})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSigner, err)
	}
	if s.Algorithm() != "ed25519" {
		return nil, fmt.Errorf("%w: not an Ed25519 key", ErrSigner)
	}
	// the identity rule is the verifier's: a probe under the qualification kind refuses a key of another identity
	probe := sigverify.Signed{Kind: sigverify.ConnectorQualificationV2, Tenant: "probe", KeyID: s.KeyID(), Canon: []byte(`{"tenant_id":"probe"}`)}
	if err := reg.Authorise(probe); errors.Is(err, sigverify.ErrIdentity) || errors.Is(err, sigverify.ErrUnknownKey) {
		return nil, fmt.Errorf("%w: the key is not of the identity %s", ErrSigner, qualsig.Identity)
	}
	return &Signer{s: s, own: reg}, nil
}

// Sign returns the signature of r for tenantID under the signer's key. It does not read r.Sig.
func (s *Signer) Sign(ctx context.Context, tenantID string, r contracts.ConnectorQualificationRecordV1) (contracts.CommonV1Sig, error) {
	if s == nil || s.s == nil || s.own == nil {
		return contracts.CommonV1Sig{}, ErrRecord
	}
	canon, err := qualsig.Canonical(tenantID, r)
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("%w: %w", ErrRecord, err)
	}
	signed, err := signing.SignJCSWith(ctx, s.s, signing.QualificationTag, canon)
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("%w: %w", ErrRecord, err)
	}
	if err := s.own.Authorise(sigverify.Signed{Kind: sigverify.ConnectorQualificationV2, Tenant: tenantID, KeyID: signed.KeyID, Value: signed.Value, Canon: canon}); err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("%w: the signer's signature does not verify under its own public key", ErrRecord)
	}
	return contracts.CommonV1Sig{KeyId: signed.KeyID, Value: signed.Value}, nil
}

// Seal signs r for tenantID and returns the signed record's bytes: the RFC 8785 form of the whole record with its signature. These are the bytes the qualification table stores and hashes (migration
// 0050). The tenant is signed, not stored.
func (s *Signer) Seal(ctx context.Context, tenantID string, r contracts.ConnectorQualificationRecordV1) ([]byte, error) {
	sig, err := s.Sign(ctx, tenantID, r)
	if err != nil {
		return nil, err
	}
	r.Sig = sig
	out, err := crypto.CanonicalJSON(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRecord, err)
	}
	return out, nil
}
