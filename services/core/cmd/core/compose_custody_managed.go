package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
	"github.com/Noemai-org/noema/services/core/platform/signer/managedcustody"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// managedSignerIn is what the managed signer of one identity is composed from (SEC-24; A2015, A2132, A2146; REQ-SEC-005; INV-29).
type managedSignerIn struct {
	// Settings are the key service's settings (the deployment's document): the keys of each identity, the mounted credential file of its own power, the endpoint.
	Settings awskms.Settings
	Deps     awskms.SignerDeps
	Identity string
	// Published reads the public key the verifiers hold under a key ID (the public-key directory, signing_key).
	Published func(keyID string) (ed25519.PublicKey, bool)
	// Registry is the verifier the start-up probe is checked through, as the live path checks.
	Registry sigverify.Authoriser
	// ProbeKind is the kind of signed object the identity signs.
	ProbeKind sigverify.Kind
}

// managedSignerOf opens the managed signer of the newest key the settings name for the identity, through managedcustody.Open: the key must be published to the verifiers, the service must hold the pinned
// public key, and a probe signature must verify through the directory. Any failure gives an error and no signer, so the identity stays "not managed" and a real tenant's GOVERNED stays ASSISTED.
func managedSignerOf(ctx context.Context, in managedSignerIn) (signer.Signer, error) {
	if in.Identity == "" || in.Published == nil || in.Registry == nil || in.ProbeKind == "" {
		return nil, errors.New("cmd/core: the managed signer needs an identity, the public-key directory, the registry and the probe kind")
	}
	keyID, _ := in.Settings.Newest(in.Identity)
	if keyID == "" {
		return nil, fmt.Errorf("cmd/core: the key-service settings name no key for the identity %q", in.Identity)
	}
	pub, ok := in.Published(keyID)
	if !ok {
		return nil, fmt.Errorf("cmd/core: the key %s is not published to the verifiers", keyID)
	}
	cfg, err := in.Settings.Config(keyID, pub, in.Deps)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the managed signer of %s: %w", keyID, err)
	}
	return managedcustody.Open(ctx, managedcustody.Spec{Config: cfg, New: in.Settings.Build, Published: in.Published, Registry: in.Registry, ProbeKind: in.ProbeKind})
}
