package grants

import (
	"errors"
	"regexp"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// AlgorithmHMACSHA256 names the only signing algorithm of slice 1 (SEC-19; SoT §47.4). Per-power Ed25519 signers follow in SEC-20.
const AlgorithmHMACSHA256 = "hmac-sha256"

// Signer signs a message under one key ID. A key ID names its algorithm: in slice 1 the only Signer is the HMAC key ring, and its key IDs are grant.hmac.N.
// A Signer holds its key; nothing here hands the key out.
type Signer interface {
	KeyID() string
	Algorithm() string
	// Sign returns the signature of msg as lower-case hex.
	Sign(msg []byte) (string, error)
}

// Verifier verifies a signature under the key it names. It fails closed: an unknown key ID or a bad signature is false.
type Verifier interface {
	VerifyBytes(sig contracts.CommonV1Sig, msg []byte) bool
}

// ErrNoSigner is returned when a nil ring is asked to sign.
var ErrNoSigner = errors.New("grants: there is no signing key")

// KeyID is the identifier of the key that signs: the newest key of the ring. A nil ring has none.
func (k *Keys) KeyID() string {
	if k == nil {
		return ""
	}
	return k.signing
}

// Algorithm is HMAC-SHA-256: the ring holds HMAC keys only.
func (k *Keys) Algorithm() string { return AlgorithmHMACSHA256 }

// Sign signs msg under the newest key. The bytes are what the ring signed before this interface existed.
func (k *Keys) Sign(msg []byte) (string, error) {
	if k == nil || k.ring == nil {
		return "", ErrNoSigner
	}
	return k.ring.SignWith(k.signing, msg)
}

var hmacKeyIDRe = regexp.MustCompile(`^grant\.hmac\.[1-9][0-9]{0,5}$`)

// IsHMACKeyID reports whether id is of the form the grant keys are mounted under, grant.hmac.<version> (keyfiles.IDPrefix).
func IsHMACKeyID(id string) bool { return hmacKeyIDRe.MatchString(id) }
