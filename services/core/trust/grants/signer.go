package grants

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// AlgorithmHMACSHA256 names the only signing algorithm of slice 1.
const AlgorithmHMACSHA256 = "hmac-sha256"

// Signer signs a message under one key ID.
type Signer interface {
	KeyID() string
	Algorithm() string
	Sign(msg []byte) (string, error)
}

// Verifier verifies a signature under the key it names.
type Verifier interface {
	VerifyBytes(sig contracts.CommonV1Sig, msg []byte) bool
}

func (k *Keys) KeyID() string                   { return "" }
func (k *Keys) Algorithm() string               { return "" }
func (k *Keys) Sign(msg []byte) (string, error) { return "", errors.New("unimplemented") }

// IsHMACKeyID is unimplemented.
func IsHMACKeyID(string) bool { return true }
