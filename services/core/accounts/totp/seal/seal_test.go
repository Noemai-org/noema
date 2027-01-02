package seal_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/accounts/totp/seal"
)

// R55: a TOTP secret is sealed with the standard library's AES-256-GCM, a random nonce for every seal, and a key from a file-mounted set with an ID so that keys can rotate. The keys below
// are synthetic (AGENT-25).
func key(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func sealer(t *testing.T, current string, keys map[string][]byte) *seal.Sealer {
	t.Helper()
	s, err := seal.New(current, keys)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRoundTripBindsTheAccountAndNeverShowsThePlaintext(t *testing.T) {
	s := sealer(t, "k1", map[string][]byte{"k1": key(1)})
	sealed, id, err := s.Seal("JBSWY3DPEHPK3PXP", "acc_1")
	if err != nil || id != "k1" {
		t.Fatalf("seal: %v %q", err, id)
	}
	if strings.Contains(sealed, "JBSWY3DPEHPK3PXP") {
		t.Fatal("the plaintext is in the sealed value")
	}
	got, err := s.Open(sealed, "acc_1")
	if err != nil || got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := s.Open(sealed, "acc_2"); err == nil {
		t.Fatal("a secret sealed for one account opened for another")
	}
}

func TestEverySealUsesANewNonce(t *testing.T) {
	s := sealer(t, "k1", map[string][]byte{"k1": key(1)})
	a, _, _ := s.Seal("JBSWY3DPEHPK3PXP", "acc_1")
	b, _, _ := s.Seal("JBSWY3DPEHPK3PXP", "acc_1")
	if a == b {
		t.Fatal("two seals of one secret are identical: the nonce was reused")
	}
}

func TestATamperedValueIsRefused(t *testing.T) {
	s := sealer(t, "k1", map[string][]byte{"k1": key(1)})
	sealed, _, _ := s.Seal("JBSWY3DPEHPK3PXP", "acc_1")
	for _, bad := range []string{"", "junk", sealed[:len(sealed)-2] + "AA", strings.Replace(sealed, "k1.", "k2.", 1), sealed + "x"} {
		if _, err := s.Open(bad, "acc_1"); err == nil {
			t.Errorf("%q opened", bad)
		}
	}
}

// Rotation: a new key seals, and the old key still opens what it sealed until it is removed from the set.
func TestRotationOpensOldSealsAndSealsWithTheCurrentKey(t *testing.T) {
	old := sealer(t, "k1", map[string][]byte{"k1": key(1)})
	sealed, _, _ := old.Seal("JBSWY3DPEHPK3PXP", "acc_1")
	rot := sealer(t, "k2", map[string][]byte{"k1": key(1), "k2": key(2)})
	if got, err := rot.Open(sealed, "acc_1"); err != nil || got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("the old key no longer opens its seals: %v", err)
	}
	if _, id, _ := rot.Seal("x", "acc_1"); id != "k2" {
		t.Fatalf("sealed with %q, want the current key k2", id)
	}
	if !rot.NeedsReseal(sealed) {
		t.Fatal("a value sealed with an older key was not reported for re-sealing")
	}
	retired := sealer(t, "k2", map[string][]byte{"k2": key(2)})
	if _, err := retired.Open(sealed, "acc_1"); err == nil {
		t.Fatal("a removed key still opened its seal")
	}
}

// Keys are required and exactly 32 bytes; there is no default key.
func TestKeysAreRequiredAndThirtyTwoBytes(t *testing.T) {
	for name, tc := range map[string]struct {
		cur  string
		keys map[string][]byte
	}{
		"none": {"k1", nil}, "no current": {"k9", map[string][]byte{"k1": key(1)}}, "short": {"k1", map[string][]byte{"k1": {1, 2, 3}}},
		"empty id": {"", map[string][]byte{"": key(1)}}, "dot in id": {"k.1", map[string][]byte{"k.1": key(1)}},
	} {
		if _, err := seal.New(tc.cur, tc.keys); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
