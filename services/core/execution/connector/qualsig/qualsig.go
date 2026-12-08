// Package qualsig verifies the signature of a connector qualification record (A1024; REQ-OPS-006; INV-34, INV-29). It is the half the core holds: the Execution side loads the key ring and
// refuses a record whose signature does not verify before connector.FromRecord reads its tier. It has no way to sign: signing is the sub-package qualsig/sign, which only the ops/admin
// path may import (a test pins the importers), and the bench runner and the model service never hold the keys or call either.
//
// The signature is HMAC-SHA-256 under the label noema/connector-qualification/v1 (see internal/ring.Message). The key ring is the files of NOEMA_QUALIFICATION_KEY_DIR, at most
// NOEMA_QUALIFICATION_KEY_MAX_ACTIVE of them; neither setting has a default, so with either missing nothing loads.
//
// May import: the standard library, internal/contracts, platform/crypto. Must never: log or return key material; fall back to a default key or directory; export a way to sign.
package qualsig

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/internal/ring"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Domain is the signature's label (A1024).
const Domain = ring.Domain

// The settings that name the key ring (A1024). Neither has a default.
const (
	EnvKeyDir       = ring.EnvKeyDir
	EnvKeyMaxActive = ring.EnvKeyMaxActive
)

var (
	// ErrSignature is any failure to verify: an unsigned record, a forged one, a retired or unknown key, another label or another contract major.
	ErrSignature = errors.New("qualsig: the qualification record's signature does not verify")
	// ErrConfig and ErrKeys are the loader's refusals (see internal/ring).
	ErrConfig = ring.ErrConfig
	ErrKeys   = ring.ErrKeys
)

// Verifier checks the signature of a record. It holds keys and cannot sign.
type Verifier struct{ ring *ring.Ring }

// Load reads the key ring from dir, at most maxActive keys.
func Load(dir string, maxActive int) (*Verifier, error) {
	r, err := ring.Load(dir, maxActive)
	if err != nil {
		return nil, err
	}
	return &Verifier{ring: r}, nil
}

// FromEnv loads the ring that the two settings name. With either missing or malformed it returns ErrConfig and no verifier: the process refuses to start.
func FromEnv(getenv func(string) string) (*Verifier, error) {
	dir, n, err := ring.Settings(getenv)
	if err != nil {
		return nil, err
	}
	return Load(dir, n)
}

// Verify is nil only for a record whose signature verifies under the key its sig.key_id names, which must be active. Any other outcome is ErrSignature. A nil Verifier refuses everything.
func (v *Verifier) Verify(r *contracts.ConnectorQualificationRecordV1) error {
	if v == nil || v.ring == nil || r == nil {
		return ErrSignature
	}
	msg, err := ring.Message(*r, r.Sig.KeyId)
	if err != nil || !v.ring.Verify(r.Sig.KeyId, msg, r.Sig.Value) {
		return fmt.Errorf("%w", ErrSignature)
	}
	return nil
}
