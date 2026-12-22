package trustkey

import (
	"crypto/ed25519"
	"errors"
)

// Identity is the signing identity of Trust's grants, confirmations and Decision Records: key IDs are trust.ed25519.<N> (SoT §47.4).
const Identity = "trust"

// Options says how many keys may be mounted at once: the rotation overlap (REQ-SEC-005). There is no default.
type Options struct{ MaxActive int }

// Ring is the file-backed signing ring of the identity trust.
type Ring struct{}

// Load reads the signing keys of dir.
func Load(dir string, opt Options) (*Ring, error) { return nil, errors.New("trustkey: not built") }

// KeyID is the ID of the key that signs.
func (r *Ring) KeyID() string { return "" }

// Algorithm is "ed25519".
func (r *Ring) Algorithm() string { return "" }

// Sign signs msg under the newest key and returns 128 lower-case hex characters.
func (r *Ring) Sign(msg []byte) (string, error) { return "", errors.New("trustkey: not built") }

// Public is the public half of every key of the ring, by key ID.
func (r *Ring) Public() map[string]ed25519.PublicKey { return nil }
