package sigverify

import (
	"errors"
)

// ErrDuplicatePublicKey is returned by NewRegistry when two key IDs hold the same Ed25519 public key (SEC-18b; REQ-SEC-005, SoT §47.4).
// It wraps ErrRegistry. One key under two IDs would let a revoked or retired key's holder keep a valid ACTIVE ID.
var ErrDuplicatePublicKey = errors.New("sigverify: the key set is not usable: one public key is registered under two key IDs")

// refuseDuplicatePublicKeys is the stub of the red commit: it refuses nothing.
func refuseDuplicatePublicKeys(map[string]Key) error { return nil }
