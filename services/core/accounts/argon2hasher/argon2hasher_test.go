package argon2hasher_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/argon2hasher"
)

// A test-sized cost, not a recommendation: the real values are the Founder's.
var small = argon2hasher.Params{MemoryKiB: 64, Iterations: 1, Parallelism: 1, SaltBytes: 16, KeyBytes: 32}

var _ accounts.PasswordHasher = (*argon2hasher.Hasher)(nil)

// AGENT-16: no default cost.
func TestNoDefaults(t *testing.T) {
	if _, err := argon2hasher.New(argon2hasher.Params{}); err == nil {
		t.Fatal("a zero cost was accepted")
	}
	for _, p := range []argon2hasher.Params{{MemoryKiB: 0, Iterations: 1, Parallelism: 1, SaltBytes: 16, KeyBytes: 32}, {MemoryKiB: 64, Iterations: 1, Parallelism: 1, SaltBytes: 8, KeyBytes: 32}} {
		if _, err := argon2hasher.New(p); err == nil {
			t.Errorf("%+v accepted", p)
		}
	}
}

// REQ-ACC-001: a password verifies against its own hash only; two hashes of one password differ (salt); a hash made at another cost still verifies.
func TestHashVerifyAndSalt(t *testing.T) {
	h, _ := argon2hasher.New(small)
	a, _ := h.Hash("a synthetic test password")
	b, _ := h.Hash("a synthetic test password")
	if a == b || !strings.HasPrefix(a, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Fatalf("hashes: %q %q", a, b)
	}
	if ok, err := h.Verify(a, "a synthetic test password"); !ok || err != nil {
		t.Fatalf("own password: %v %v", ok, err)
	}
	if ok, _ := h.Verify(a, "another password"); ok {
		t.Fatal("a wrong password verified")
	}
	bigger := small
	bigger.Iterations = 2
	h2, _ := argon2hasher.New(bigger)
	if ok, _ := h2.Verify(a, "a synthetic test password"); !ok {
		t.Fatal("a hash made at a lower cost must still verify")
	}
}

// A malformed stored hash is an error and never a match.
func TestMalformedHashIsNeverAMatch(t *testing.T) {
	h, _ := argon2hasher.New(small)
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=64,t=1,p=1$AAAA$AAAA", "$argon2id$v=18$m=64,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=0,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=64,t=1,p=1$!!$AAAA", "$argon2id$v=19$m=64,t=1,p=1$AAAA$"} {
		if ok, err := h.Verify(bad, "x"); ok || err == nil {
			t.Errorf("%q: %v %v", bad, ok, err)
		}
	}
}
