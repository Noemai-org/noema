package sigverify

import (
	"bytes"
	"fmt"
	"sort"
)

// ErrDuplicatePublicKey is returned by NewRegistry when two key IDs hold the same Ed25519 public key (SEC-18b; REQ-SEC-005, SoT §47.4).
// It wraps ErrRegistry. One key under two IDs would let a revoked or retired key's holder keep a valid ACTIVE ID.
var ErrDuplicatePublicKey = fmt.Errorf("%w: one public key is registered under two key IDs", ErrRegistry)

// refuseDuplicatePublicKeys refuses two Ed25519 keys with equal public bytes, whatever their standing. HMAC keys are not compared: they are
// read-only replay material and may share a secret across the legacy and the current form of one ID. The message names the two IDs in sorted
// order and never key bytes.
func refuseDuplicatePublicKeys(keys map[string]Key) error {
	ids := make([]string, 0, len(keys))
	for id, k := range keys {
		if k.Algorithm == Ed25519 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			if bytes.Equal(keys[a].Public, keys[b].Public) {
				return fmt.Errorf("%w: %s, %s", ErrDuplicatePublicKey, a, b)
			}
		}
	}
	return nil
}
