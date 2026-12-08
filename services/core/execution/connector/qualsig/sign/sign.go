// Package sign signs a connector qualification record (A1024; REQ-OPS-006; INV-34). Only the ops/admin path imports it: records are signed through that path and nowhere else, so the
// bench runner, the model service, and the core's own Execution and Trust never sign one (a test pins the importers and the places the key directory may be named). The verifying half is
// the parent package, which holds the same key ring and cannot sign.
//
// May import: the standard library, internal/contracts, platform/crypto and the qualsig ring. Must never: be imported outside cmd/ops; print or return a key.
package sign

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/internal/ring"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// ErrRecord is a record that has no signed form (another contract major).
var ErrRecord = errors.New("sign: the qualification record cannot be signed")

// Signer signs under the newest key of the ring.
type Signer struct{ ring *ring.Ring }

// Load reads the key ring from dir, at most maxActive keys.
func Load(dir string, maxActive int) (*Signer, error) {
	r, err := ring.Load(dir, maxActive)
	if err != nil {
		return nil, err
	}
	return &Signer{ring: r}, nil
}

// FromEnv loads the ring that NOEMA_QUALIFICATION_KEY_DIR and NOEMA_QUALIFICATION_KEY_MAX_ACTIVE name. With either missing it returns an error and no signer.
func FromEnv(getenv func(string) string) (*Signer, error) {
	dir, n, err := ring.Settings(getenv)
	if err != nil {
		return nil, err
	}
	return Load(dir, n)
}

// Sign returns the signature of r under the newest key: HMAC-SHA-256 over the label noema/connector-qualification/v1, one 0x00 byte and the RFC 8785 form of r with sig.value removed and
// sig.key_id kept. It does not read r.Sig.
func (s *Signer) Sign(r contracts.ConnectorQualificationRecordV1) (contracts.CommonV1Sig, error) {
	if s == nil || s.ring == nil {
		return contracts.CommonV1Sig{}, ErrRecord
	}
	id := s.ring.Newest()
	msg, err := ring.Message(r, id)
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("%w: %w", ErrRecord, err)
	}
	v, err := s.ring.Sign(id, msg)
	if err != nil {
		return contracts.CommonV1Sig{}, fmt.Errorf("%w: %w", ErrRecord, err)
	}
	return contracts.CommonV1Sig{KeyId: id, Value: v}, nil
}

// Seal signs r and returns the signed record's bytes: the RFC 8785 form of the whole record with its signature. These are the bytes the qualification table stores and hashes (migration 0050).
func (s *Signer) Seal(r contracts.ConnectorQualificationRecordV1) ([]byte, error) {
	sig, err := s.Sign(r)
	if err != nil {
		return nil, err
	}
	r.Sig = sig
	out, err := crypto.CanonicalJSON(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRecord, err)
	}
	return out, nil
}
