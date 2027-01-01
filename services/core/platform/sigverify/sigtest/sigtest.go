// Package sigtest makes SYNTHETIC Ed25519 signing keys for tests (AGENT-25), under real key IDs, so a test signs a grant the way Trust does and verifies it through the registry
// that Execution holds. The seeds are derived from a label and the key ID, so a run is repeatable and no two tests that use different labels share a key. Nothing here is a secret,
// and nothing here loads a key from a file: the file backend is trust/grants/trustkey, which only package trust may import.
//
// May be imported by test files only (the lint rule signer-test-import of tools/lint; SEC-20).
package sigtest

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// Ring is a set of SYNTHETIC Ed25519 keys. The first key ID signs.
type Ring struct {
	ids  []string
	priv map[string]ed25519.PrivateKey
}

// NewRing makes a ring of the key IDs given, the first of which signs. Each ID must be of the form <identity>.ed25519.<N>.
func NewRing(t testing.TB, label string, ids ...string) *Ring {
	t.Helper()
	if len(ids) == 0 {
		t.Fatal("sigtest: a ring needs a key ID")
	}
	return Synthetic(label, ids...)
}

// Synthetic is NewRing for a caller that has no testing.TB (a simulation world built by a constructor). It panics on no key ID, which is a mistake in the test and never data.
func Synthetic(label string, ids ...string) *Ring {
	if len(ids) == 0 {
		panic("sigtest: a ring needs a key ID")
	}
	r := &Ring{ids: append([]string(nil), ids...), priv: map[string]ed25519.PrivateKey{}}
	for _, id := range ids {
		seed := sha256.Sum256([]byte(fmt.Sprintf("SYNTHETIC sigtest seed %s %s (AGENT-25)", label, id)))
		r.priv[id] = ed25519.NewKeyFromSeed(seed[:])
	}
	return r
}

// KeyID is the ID of the key that signs.
func (r *Ring) KeyID() string { return r.ids[0] }

// Algorithm is "ed25519".
func (r *Ring) Algorithm() string { return "ed25519" }

// Sign signs msg under the signing key and returns 128 lower-case hex characters.
func (r *Ring) Sign(ctx context.Context, msg []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return r.SignWith(r.ids[0], msg)
}

// SignWith signs msg under the named key. A test uses it to make a signature under a retired or an unregistered key.
func (r *Ring) SignWith(keyID string, msg []byte) (string, error) {
	k, ok := r.priv[keyID]
	if !ok {
		return "", fmt.Errorf("sigtest: no key %s", keyID)
	}
	return hex.EncodeToString(ed25519.Sign(k, msg)), nil
}

// Public is the public half of the named key.
func (r *Ring) Public(keyID string) ed25519.PublicKey {
	k, ok := r.priv[keyID]
	if !ok {
		return nil
	}
	return k.Public().(ed25519.PublicKey)
}

// Registry is the verifying registry of the ring: every key ACTIVE, except those named in status.
func (r *Ring) Registry(t testing.TB, status map[string]sigverify.Status) *sigverify.Registry {
	t.Helper()
	reg, err := r.RegistryOf(status)
	if err != nil {
		t.Fatalf("sigtest: %v", err)
	}
	return reg
}

// RegistryOf is Registry without a testing.TB.
func (r *Ring) RegistryOf(status map[string]sigverify.Status) (*sigverify.Registry, error) {
	keys := make([]sigverify.Key, 0, len(r.ids))
	for _, id := range r.ids {
		st := sigverify.StatusActive
		if s, ok := status[id]; ok {
			st = s
		}
		keys = append(keys, sigverify.Key{ID: id, Algorithm: sigverify.Ed25519, Public: r.Public(id), Status: st})
	}
	return sigverify.NewRegistry(keys)
}

// Authoriser is the registry of the ring with every key ACTIVE, for a test that builds a Controller; it panics on a key ID the registry refuses, which is a mistake in the test.
func (r *Ring) Authoriser() *sigverify.Registry {
	reg, err := r.RegistryOf(nil)
	if err != nil {
		panic(err)
	}
	return reg
}
