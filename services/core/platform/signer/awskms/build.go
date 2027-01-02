package awskms

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

// SignerDeps are what a signer needs that the settings do not hold.
type SignerDeps struct {
	Clock      clock.Clock
	HTTP       *http.Client
	Observer   signer.Observer
	RealTenant bool
	// Sleep pauses between the attempts of one signature; nil waits on a timer.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Config is the managed.Config of one key version: the provider key the settings map to the key ID, the settings of the signer, and the mounted credential file of the key's own power, read again at
// every signature (A2132). A key that is not in the settings has no Config.
func (s Settings) Config(keyID string, pub ed25519.PublicKey, d SignerDeps) (managed.Config, error) {
	file, ok := s.CredentialFile(keyID)
	if !ok {
		return managed.Config{}, errors.New(errPrefix + "the key is not in the settings")
	}
	return managed.Config{KeyID: keyID, ProviderKey: s.Keys[keyID], Public: pub, Region: s.Region, Settings: s.Managed, Creds: managed.NewFileCredentials(file), RealTenant: d.RealTenant,
		Clock: d.Clock, HTTP: d.HTTP, Observer: d.Observer, Sleep: d.Sleep}, nil
}

// Build builds the signer of a Config at the endpoint of the settings. It is the factory platform/signer/managedcustody.Open takes.
func (s Settings) Build(c managed.Config) (*managed.Signer, error) {
	return managed.NewAt(c, s.Endpoint)
}

// NewSigner is Config and Build for one key version.
func (s Settings) NewSigner(keyID string, pub ed25519.PublicKey, d SignerDeps) (*managed.Signer, error) {
	c, err := s.Config(keyID, pub, d)
	if err != nil {
		return nil, err
	}
	return s.Build(c)
}
