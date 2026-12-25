// Package qualsig verifies the signature of a connector qualification record (A1024, A2010; REQ-OPS-006, REQ-SEC-005; INV-34, INV-29; SoT §47.4). It is the half the core holds: the Execution side
// loads the PUBLIC keys of the identity `qualification` and refuses a record whose signature does not verify before connector.FromRecord reads its tier. It holds no private key and has no way to
// sign: signing is the sub-package qualsig/sign, which only the ops/admin path may import (a test pins the importers), and the bench runner and the model service never hold the keys.
//
// The signature is Ed25519 (A2010) under the tag noema/connector-qualification/v2 (execution/signing.QualificationTag), over the record without its sig member AND the tenant it is stored for
// (Canonical), so a record signed for one tenant verifies for no other. Verification is the version- and algorithm-aware registry of platform/sigverify, kind ConnectorQualificationV2: only an
// ACTIVE Ed25519 key of the identity `qualification` authorises. The old form, HMAC under the label noema/connector-qualification/v1, authorises nothing: the live Verifier refuses it, and only the
// Replayer verifies it, read-only, for audit; an old record is no qualification until the kit's record is posted again and sealed with Ed25519.
//
// The settings are NOEMA_QUALIFICATION_PUBLIC_KEY_DIR (the directory of `qualification.ed25519.<N>.pub` files and archive.jsonl, as platform/sigverify/keydir reads it) and
// NOEMA_QUALIFICATION_KEY_MAX_ACTIVE (the rotation overlap); neither has a default, so with either missing nothing loads.
//
// May import: the standard library, internal/contracts, platform/crypto, platform/sigverify and its keydir. Must never: log or return key material; fall back to a default key or directory; hold a
// private key (no import of execution/signing or platform/signer); export a way to sign.
package qualsig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/internal/ring"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
)

// Identity is the signing identity of connector qualification records: their keys are qualification.ed25519.<N> (A2010).
const Identity = sigverify.IdentityQualification

// The settings that name the verifying keys (A1024, A2010). Neither has a default.
const (
	EnvPublicKeyDir = "NOEMA_QUALIFICATION_PUBLIC_KEY_DIR"
	EnvKeyMaxActive = "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE"
)

var (
	// ErrSignature is any failure to verify: an unsigned record, a forged one, a retired, revoked or unknown key, an HMAC record, another tenant, another label or another contract major.
	ErrSignature = errors.New("qualsig: the qualification record's signature does not verify")
	// ErrConfig and ErrKeys are the loader's refusals.
	ErrConfig = errors.New("qualification keys: the public key directory and the rotation overlap must be set")
	ErrKeys   = errors.New("qualification keys: the key directory is not usable")
)

// Canonical is the body a qualification signature covers: the RFC 8785 form of the record without its sig member and with `tenant_id`, the tenant the record is stored for. The tenant is signed
// but not stored (the stored bytes are the sealed record, A1040), so the same bytes verify for that tenant only. Only contract major 1 has a signed form.
func Canonical(tenantID string, rec contracts.ConnectorQualificationRecordV1) ([]byte, error) {
	if tenantID == "" {
		return nil, ErrSignature
	}
	doc, err := body(rec)
	if err != nil {
		return nil, err
	}
	doc["tenant_id"] = tenantID
	return crypto.CanonicalJSON(doc)
}

// LegacyCanonical is the body of the old HMAC form: the same record without sig and without a tenant (A1040). It exists for the read-only replay path and its tests.
func LegacyCanonical(rec contracts.ConnectorQualificationRecordV1) ([]byte, error) {
	doc, err := body(rec)
	if err != nil {
		return nil, err
	}
	return crypto.CanonicalJSON(doc)
}

func body(rec contracts.ConnectorQualificationRecordV1) (map[string]any, error) {
	if !strings.HasPrefix(string(rec.SchemaVersion), "1.") {
		return nil, fmt.Errorf("%w: another contract major has no signed form", ErrSignature)
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSignature, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // an integer stays an integer: a float never reaches a signature (INV-21)
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSignature, err)
	}
	delete(doc, "sig")
	return doc, nil
}

// Verifier checks the signature of a record for the live path. It holds public keys and cannot sign.
type Verifier struct{ reg *sigverify.Registry }

// NewVerifier makes a Verifier over a registry of verifying keys. A nil registry is ErrConfig.
func NewVerifier(reg *sigverify.Registry) (*Verifier, error) {
	if reg == nil {
		return nil, ErrConfig
	}
	return &Verifier{reg: reg}, nil
}

// Load reads the public keys of the identity `qualification` from dir (platform/sigverify/keydir), at most maxActive of them active.
func Load(dir string, maxActive int) (*Verifier, error) {
	reg, err := keydir.Load(Identity, dir, keydir.Options{MaxActive: maxActive})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeys, err)
	}
	return NewVerifier(reg)
}

// FromEnv loads the keys that the two settings name. With either missing or malformed it returns ErrConfig and no verifier: the process refuses to start.
func FromEnv(getenv func(string) string) (*Verifier, error) {
	dir, n, err := settings(getenv)
	if err != nil {
		return nil, err
	}
	return Load(dir, n)
}

func settings(getenv func(string) string) (string, int, error) {
	dir := getenv(EnvPublicKeyDir)
	n, convErr := strconv.Atoi(getenv(EnvKeyMaxActive))
	if dir == "" || convErr != nil || n < 1 {
		return "", 0, ErrConfig
	}
	return dir, n, nil
}

// Verify is nil only for a record whose signature verifies, for tenantID, under an ACTIVE Ed25519 key of the identity `qualification` that its sig.key_id names. Any other outcome is ErrSignature
// (an HMAC record included). A nil Verifier refuses everything.
func (v *Verifier) Verify(tenantID string, r *contracts.ConnectorQualificationRecordV1) error {
	if v == nil || v.reg == nil || r == nil {
		return ErrSignature
	}
	canon, err := Canonical(tenantID, *r)
	if err != nil {
		return ErrSignature
	}
	if err := v.reg.Authorise(sigverify.Signed{Kind: sigverify.ConnectorQualificationV2, Tenant: tenantID, KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: canon}); err != nil {
		return fmt.Errorf("%w", ErrSignature)
	}
	return nil
}

// Replayer verifies a stored record read-only, for replay and audit (PurposeReplay): an Ed25519 record under any key of the identity, retired ones included, and an old HMAC record under the old
// ring. It decides nothing: it has no Verify method, so it cannot stand where the gate's verifier stands, and it returns no tier.
type Replayer struct{ ed, hmac *sigverify.Registry }

// NewReplayer makes a Replayer over an Ed25519 registry and, for old records, an HMAC one. Either may be nil.
func NewReplayer(ed, hmac *sigverify.Registry) *Replayer { return &Replayer{ed: ed, hmac: hmac} }

// LoadReplay reads the public keys of dir as Load does and, when hmacDir is not empty, the old HMAC ring of hmacDir (files `qualification.hmac.<N>.key`). The old keys are registered as retired:
// they replay and authorise nothing.
func LoadReplay(dir, hmacDir string, maxActive int) (*Replayer, error) {
	reg, err := keydir.Load(Identity, dir, keydir.Options{MaxActive: maxActive})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeys, err)
	}
	var old *sigverify.Registry
	if hmacDir != "" {
		secrets, err := ring.LoadSecrets(hmacDir, maxActive)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrKeys, err)
		}
		keys := make([]sigverify.Key, 0, len(secrets))
		for id, secret := range secrets {
			keys = append(keys, sigverify.Key{ID: id, Algorithm: sigverify.HMACSHA256, Secret: secret, Status: sigverify.StatusRetired})
		}
		if old, err = sigverify.NewRegistry(keys); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrKeys, err)
		}
	}
	return NewReplayer(reg, old), nil
}

// Replay is nil for a record whose signature verified in the past: an Ed25519 record for tenantID, or an old HMAC record. It is read-only: nothing is authorised.
func (p *Replayer) Replay(tenantID string, r *contracts.ConnectorQualificationRecordV1) error {
	if p == nil || r == nil {
		return ErrSignature
	}
	if strings.HasPrefix(r.Sig.KeyId, ring.IDPrefix) {
		if p.hmac == nil {
			return ErrSignature
		}
		canon, err := LegacyCanonical(*r)
		if err != nil {
			return ErrSignature
		}
		if err := p.hmac.Verify(sigverify.PurposeReplay, sigverify.Signed{Kind: sigverify.ConnectorQualificationV1, Tenant: tenantID, KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: canon}); err != nil {
			return fmt.Errorf("%w", ErrSignature)
		}
		return nil
	}
	if p.ed == nil {
		return ErrSignature
	}
	canon, err := Canonical(tenantID, *r)
	if err != nil {
		return ErrSignature
	}
	if err := p.ed.Verify(sigverify.PurposeReplay, sigverify.Signed{Kind: sigverify.ConnectorQualificationV2, Tenant: tenantID, KeyID: r.Sig.KeyId, Value: r.Sig.Value, Canon: canon}); err != nil {
		return fmt.Errorf("%w", ErrSignature)
	}
	return nil
}
