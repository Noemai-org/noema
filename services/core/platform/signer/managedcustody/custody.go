package managedcustody

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

const errPrefix = "managedcustody: "

// ErrCustody marks a refusal to start. Its text never holds a key, a reference or a provider's words.
var ErrCustody = errors.New(errPrefix + "the managed signer cannot start")

// Spec is what Open needs.
type Spec struct {
	Config managed.Config
	// New builds the Signer; nil means managed.New. A test passes one that names the double's endpoint.
	New func(managed.Config) (*managed.Signer, error)
	// Published reads the public key the verifiers hold under a key ID (the public-key directory).
	Published func(keyID string) (ed25519.PublicKey, bool)
	// Registry is the verifier the probe is checked through, as the live path checks.
	Registry sigverify.Authoriser
	// ProbeKind is the kind of signed object the identity signs; the probe is a body of that kind.
	ProbeKind sigverify.Kind
}

var probeCanon = []byte(`{"tenant_id":"ten_probe"}`)

// Open returns the Signer of the key version, or an error that wraps ErrCustody and no Signer.
func Open(ctx context.Context, s Spec) (signer.Signer, error) {
	if s.Published == nil || s.Registry == nil || s.ProbeKind == "" {
		return nil, fmt.Errorf("%w: the directory, the registry and the probe kind are required", ErrCustody)
	}
	pub, ok := s.Published(s.Config.KeyID)
	if !ok || !pub.Equal(s.Config.Public) {
		return nil, fmt.Errorf("%w: the key is not published to the verifiers as the pinned key", ErrCustody)
	}
	build := s.New
	if build == nil {
		build = managed.New
	}
	ms, err := build(s.Config)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCustody, err)
	}
	if err := ms.Pin(ctx); err != nil {
		return nil, fmt.Errorf("%w: the service does not hold the pinned public key: %w", ErrCustody, err)
	}
	msg, err := sigverify.SigningMessage(s.ProbeKind, probeCanon)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCustody, err)
	}
	sig, err := ms.Sign(ctx, msg)
	if err != nil {
		return nil, fmt.Errorf("%w: the key cannot sign: %w", ErrCustody, err)
	}
	if err := s.Registry.Authorise(sigverify.Signed{Kind: s.ProbeKind, Tenant: "ten_probe", KeyID: ms.KeyID(), Value: sig, Canon: probeCanon}); err != nil {
		return nil, fmt.Errorf("%w: what the service signs does not verify through the public-key directory", ErrCustody)
	}
	return ms, nil
}
