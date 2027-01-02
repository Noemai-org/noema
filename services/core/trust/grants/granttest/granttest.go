// Package granttest makes SYNTHETIC signing keys for Trust's tests (AGENT-25): the ring of Trust's Ed25519 keys under real key IDs (trust.ed25519.2 signs, trust.ed25519.1 is still active, a rotation
// overlap) and the verifier built from the registry of their public keys. It is what the HMAC key ring of grants.NewKeys was in the tests of every package that issues or checks a grant (SEC-20).
// Nothing here is a secret and nothing here loads a key from a file (that is trust/grants/trustkey, which only package trust may import).
//
// May be imported by test files and by test-support packages only (the lint rule signer-test-import of tools/lint).
package granttest

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// The key IDs of the ring: the first signs.
const (
	NewestID = "trust.ed25519.2"
	OlderID  = "trust.ed25519.1"
)

// Keys is Trust's synthetic ring and its verifier. It is a grants.Signer (the embedded ring signs under NewestID).
type Keys struct {
	*sigtest.Ring
	V *grants.Verifier
}

// New makes the ring for a label; two labels give two different rings.
func New(t testing.TB, label string) *Keys {
	t.Helper()
	r := sigtest.NewRing(t, label, NewestID, OlderID)
	v, err := grants.NewVerifier(r.Registry(t, nil))
	if err != nil {
		t.Fatalf("granttest: %v", err)
	}
	return &Keys{Ring: r, V: v}
}

// Verify checks a decision-grant.v1 as the live path does.
func (k *Keys) Verify(g contracts.DecisionGrantV1) error { return k.V.VerifyGrant(g) }

// VerifyV2 checks a decision-grant.v2.
func (k *Keys) VerifyV2(g contracts.DecisionGrantV2) error { return k.V.VerifyGrantV2(g) }

// VerifyRecord checks a Decision Record v2.
func (k *Keys) VerifyRecord(r contracts.DecisionRecordV2) error { return k.V.VerifyRecord(r) }

// VerifyRecordAt checks a Decision Record v2 and its window.
func (k *Keys) VerifyRecordAt(r contracts.DecisionRecordV2, now time.Time) error {
	return k.V.VerifyRecordAt(r, now)
}

// VerifyRecordV3 checks a Decision Record v3.
func (k *Keys) VerifyRecordV3(r contracts.DecisionRecordV3) error { return k.V.VerifyRecordV3(r) }

// VerifyRecordV3At checks a Decision Record v3 and its window.
func (k *Keys) VerifyRecordV3At(r contracts.DecisionRecordV3, now time.Time) error {
	return k.V.VerifyRecordV3At(r, now)
}

// SignRecordV4 signs a Decision Record v4 under the newest key.
func (k *Keys) SignRecordV4(r contracts.DecisionRecordV4) (contracts.CommonV1Sig, error) {
	return grants.SignRecordV4(context.Background(), k.Ring, r)
}

func (k *Keys) SignRecordV5(r contracts.DecisionRecordV5) (contracts.CommonV1Sig, error) {
	return grants.SignRecordV5(context.Background(), k.Ring, r)
}

// VerifyRecordV4 checks a Decision Record v4.
func (k *Keys) VerifyRecordV4(r contracts.DecisionRecordV4) error { return k.V.VerifyRecordV4(r) }

func (k *Keys) VerifyRecordV5(r contracts.DecisionRecordV5) error { return k.V.VerifyRecordV5(r) }

// VerifyRecordV4At checks a Decision Record v4 and its window.
func (k *Keys) VerifyRecordV4At(r contracts.DecisionRecordV4, now time.Time) error {
	return k.V.VerifyRecordV4At(r, now)
}

func (k *Keys) SignRecordV6(r contracts.DecisionRecordV6) (contracts.CommonV1Sig, error) {
	return grants.SignRecordV6(context.Background(), k.Ring, r)
}

func (k *Keys) VerifyRecordV6(r contracts.DecisionRecordV6) error { return k.V.VerifyRecordV6(r) }

func (k *Keys) VerifyRecordV6At(r contracts.DecisionRecordV6, now time.Time) error {
	return k.V.VerifyRecordV6At(r, now)
}

func (k *Keys) VerifyRecordV5At(r contracts.DecisionRecordV5, now time.Time) error {
	return k.V.VerifyRecordV5At(r, now)
}

// SignRecord signs a Decision Record v2 under the newest key.
func (k *Keys) SignRecord(r contracts.DecisionRecordV2) (contracts.CommonV1Sig, error) {
	return grants.SignRecordV2(context.Background(), k.Ring, r)
}

// SignRecordV3 signs a Decision Record v3 under the newest key.
func (k *Keys) SignRecordV3(r contracts.DecisionRecordV3) (contracts.CommonV1Sig, error) {
	return grants.SignRecordV3(context.Background(), k.Ring, r)
}

// Registry is the verifying registry of the ring with the named keys in the given standing.
func (k *Keys) Registry(t testing.TB, status map[string]sigverify.Status) *sigverify.Registry {
	t.Helper()
	return k.Ring.Registry(t, status)
}
