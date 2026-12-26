// SEC-18b (REQ-SEC-005; SoT §47.4, INV-03; SYNTHETIC keys, AGENT-25). Written before the check: one Ed25519 public key under two key IDs is refused,
// whatever the keys' standing, because a revoked key's holder would otherwise keep a valid ACTIVE ID.
package sigverify_test

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

func withID(k sigverify.Key, id string, st sigverify.Status) sigverify.Key {
	k.ID, k.Status = id, st
	return k
}

func TestTheSamePublicKeyUnderTwoIDsIsRefusedForEveryStanding(t *testing.T) {
	base, _ := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	states := []sigverify.Status{sigverify.StatusActive, sigverify.StatusRetired, sigverify.StatusRevoked}
	for _, a := range states {
		for _, b := range states {
			_, err := sigverify.NewRegistry([]sigverify.Key{withID(base, "trust.ed25519.1", a), withID(base, "trust.ed25519.2", b)})
			if !errors.Is(err, sigverify.ErrDuplicatePublicKey) || !errors.Is(err, sigverify.ErrRegistry) {
				t.Fatalf("%s then %s: got %v, want ErrDuplicatePublicKey wrapping ErrRegistry", a, b, err)
			}
		}
	}
}

func TestARevokedKeyCannotKeepAnActiveID(t *testing.T) {
	base, _ := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	revoked := withID(base, "trust.ed25519.1", sigverify.StatusRevoked)
	revoked.CompromisedSince = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	active := withID(base, "trust.ed25519.2", sigverify.StatusActive)
	for _, keys := range [][]sigverify.Key{{revoked, active}, {active, revoked}} {
		if _, err := sigverify.NewRegistry(keys); !errors.Is(err, sigverify.ErrDuplicatePublicKey) {
			t.Fatalf("got %v, want ErrDuplicatePublicKey", err)
		}
	}
}

func TestTheDuplicateErrorNamesBothIDsInSortedOrderAndNoKeyBytes(t *testing.T) {
	base, _ := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	other, _ := edKey(t, "grant.ed25519.1", sigverify.StatusActive)
	for _, keys := range [][]sigverify.Key{
		{withID(base, "trust.ed25519.9", sigverify.StatusActive), other, withID(base, "trust.ed25519.2", sigverify.StatusRetired)},
		{withID(base, "trust.ed25519.2", sigverify.StatusRetired), other, withID(base, "trust.ed25519.9", sigverify.StatusActive)},
	} {
		_, err := sigverify.NewRegistry(keys)
		if !errors.Is(err, sigverify.ErrDuplicatePublicKey) {
			t.Fatalf("got %v", err)
		}
		msg := err.Error()
		if !strings.Contains(msg, "trust.ed25519.2, trust.ed25519.9") {
			t.Fatalf("message %q does not name the two IDs in sorted order", msg)
		}
		if strings.Contains(msg, "grant.ed25519.1") {
			t.Fatalf("message %q names an unrelated key", msg)
		}
		for _, leak := range []string{hexOf(base.Public), hexOf(base.Public)[:16], string(base.Public)} {
			if strings.Contains(msg, leak) {
				t.Fatalf("message %q leaks key material", msg)
			}
		}
	}
}

func TestDistinctKeysAndARotationOverlapStillLoad(t *testing.T) {
	old, _ := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	next, _ := edKey(t, "trust.ed25519.2", sigverify.StatusActive)
	gone, _ := edKey(t, "trust.ed25519.3", sigverify.StatusRevoked)
	if _, err := sigverify.NewRegistry([]sigverify.Key{old, next, gone}); err != nil {
		t.Fatalf("distinct keys: %v", err)
	}
	if _, err := sigverify.NewRegistry([]sigverify.Key{withID(old, "trust.ed25519.1", sigverify.StatusRetired), next}); err != nil {
		t.Fatalf("rotation overlap: %v", err)
	}
	if _, err := sigverify.NewRegistry([]sigverify.Key{old}); err != nil {
		t.Fatalf("one key: %v", err)
	}
}

func TestHMACReplayKeysAreNotAffected(t *testing.T) {
	// hmacRegistry registers one SYNTHETIC secret under a legacy and a current-form ID, read-only for replay; the check concerns Ed25519 public keys only.
	hmacRegistry(t)
	ed, _ := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	hm := sigverify.Key{ID: "grant.hmac.1", Algorithm: sigverify.HMACSHA256, Secret: fixtureSecret(), Status: sigverify.StatusRetired}
	hm2 := hm
	hm2.ID = "grant.hmac.2"
	if _, err := sigverify.NewRegistry([]sigverify.Key{ed, hm, hm2}); err != nil {
		t.Fatalf("got %v", err)
	}
}

func hexOf(b []byte) string { return hex.EncodeToString(b) }
