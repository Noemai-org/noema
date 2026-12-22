package custody

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// Options names the two directories and the rotation overlap.
type Options struct {
	SigningDir string
	PublicDir  string
	MaxActive  int
}

// Custody holds Trust's signing identity.
type Custody struct{}

// Open loads the signing keys and publishes their public halves.
func Open(opt Options) (*Custody, error) { return nil, errors.New("custody: not built") }

// Signer is the signing handle Trust's issuer and Decision Record writer use.
func (c *Custody) Signer() grants.Signer { return nil }
