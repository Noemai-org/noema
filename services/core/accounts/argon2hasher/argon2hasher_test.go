package argon2hasher_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/argon2hasher"
)

// A test-sized cost, not a recommendation: the real values are the Founder's.
var small = argon2hasher.Params{MemoryKiB: 64, Iterations: 1, Parallelism: 1, SaltBytes: 16, KeyBytes: 32, MaxConcurrent: 2}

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

// Founder decision of 2 Jan 2027: a hash of an older cost is reported so that it is replaced at the next sign-in, one of the current cost is not, and a hash that is not argon2id
// is (it is refused by Verify anyway).
func TestNeedsRehashWhenTheCostDiffersFromTheCurrentOne(t *testing.T) {
	h, _ := argon2hasher.New(small)
	cur, _ := h.Hash("a synthetic test password")
	if h.NeedsRehash(cur) {
		t.Fatal("a hash of the current cost was reported as old")
	}
	for _, edit := range []func(*argon2hasher.Params){func(p *argon2hasher.Params) { p.Iterations++ }, func(p *argon2hasher.Params) { p.MemoryKiB *= 2 }, func(p *argon2hasher.Params) { p.Parallelism++ }, func(p *argon2hasher.Params) { p.KeyBytes += 8 }} {
		p := small
		edit(&p)
		old, _ := (func() (*argon2hasher.Hasher, error) { return argon2hasher.New(p) })()
		stored, _ := old.Hash("a synthetic test password")
		if !h.NeedsRehash(stored) {
			t.Errorf("a hash at %+v was not reported as old", p)
		}
	}
	if !h.NeedsRehash("plain$x") || !h.NeedsRehash("") {
		t.Fatal("a hash that is not argon2id must be replaced")
	}
}

// Founder decision: the most hashes one worker does at once is a required value, and it holds under load.
func TestMaxConcurrentIsRequiredAndHolds(t *testing.T) {
	p := small
	p.MaxConcurrent = 0
	if _, err := argon2hasher.New(p); err == nil {
		t.Fatal("no limit on concurrent hashes was accepted")
	}
	p.MaxConcurrent = 2
	p.MemoryKiB, p.Iterations = 4096, 2
	h, _ := argon2hasher.New(p)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = h.Hash("a synthetic test password")
		}()
	}
	wg.Wait()
	if peak := h.PeakInFlight(); peak < 1 || peak > 2 {
		t.Fatalf("peak %d, want 1 or 2", peak)
	}
}
