// Package argon2hasher is the accounts service's PasswordHasher on argon2id from golang.org/x/crypto/argon2 (OD-P-363: proposed by WEB, approved for a draft build on 1 Jan 2027;
// the Founder approves the production wiring). The library is already in go.mod; no module is added. The cost parameters are Founder values with no default: New refuses a zero
// Params. A hash carries its own parameters, so raising the cost later does not lock anyone out.
//
// The vulnerability scan of golang.org/x/crypto v0.37.0 is NOT RUN (vuln.go.dev and api.osv.dev are not reachable from the build environment); nothing here claims it is clean.
package argon2hasher

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Params are the cost of one hash. Memory is in KiB.
type Params struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	SaltBytes   uint32
	KeyBytes    uint32
	// MaxConcurrent is the most hashes this worker does at once. Each one holds MemoryKiB of memory, so it bounds the worker's memory under a flood of sign-ins. Required.
	MaxConcurrent int
}

// Hasher implements accounts.PasswordHasher.
type Hasher struct {
	p    Params
	gate chan struct{}
	mu   sync.Mutex
	now  int
	peak int
}

// New refuses any zero value: the cost is the Founder's.
func New(p Params) (*Hasher, error) {
	if p.MemoryKiB == 0 || p.Iterations == 0 || p.Parallelism == 0 || p.SaltBytes < 16 || p.KeyBytes < 16 || p.MaxConcurrent <= 0 {
		return nil, errors.New("argon2hasher: every parameter is a Founder value with no default (salt and key at least 16 bytes, at least one concurrent hash)")
	}
	return &Hasher{p: p, gate: make(chan struct{}, p.MaxConcurrent)}, nil
}

// work runs one argon2 computation inside the concurrency limit. A caller over the limit waits its turn; nothing is dropped.
func (h *Hasher) work(f func()) {
	h.gate <- struct{}{}
	h.mu.Lock()
	h.now++
	if h.now > h.peak {
		h.peak = h.now
	}
	h.mu.Unlock()
	f()
	h.mu.Lock()
	h.now--
	h.mu.Unlock()
	<-h.gate
}

// PeakInFlight is the most computations that ran at once so far; the tests and a metric read it.
func (h *Hasher) PeakInFlight() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.peak
}

// NeedsRehash is true when a stored hash was made at a cost other than the current one, or is not an argon2id hash. The replacement happens at the next successful sign-in.
func (h *Hasher) NeedsRehash(hash string) bool {
	m, t, p, key, ok := h.params(hash)
	return !ok || m != h.p.MemoryKiB || t != h.p.Iterations || p != h.p.Parallelism || key != h.p.KeyBytes
}

func (h *Hasher) params(hash string) (m, t uint32, p uint8, key uint32, ok bool) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return
	}
	raw, err := enc.DecodeString(parts[5])
	if err != nil {
		return
	}
	return m, t, p, uint32(len(raw)), true
}

var enc = base64.RawStdEncoding

// Hash returns the encoded hash of a password with a fresh salt.
func (h *Hasher) Hash(password string) (string, error) {
	salt := make([]byte, h.p.SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("argon2hasher: entropy: %w", err)
	}
	var key []byte
	h.work(func() {
		key = argon2.IDKey([]byte(password), salt, h.p.Iterations, h.p.MemoryKiB, h.p.Parallelism, h.p.KeyBytes)
	})
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, h.p.MemoryKiB, h.p.Iterations, h.p.Parallelism, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// Verify compares in constant time, with the parameters the hash carries. A malformed hash is an error, never a match.
func (h *Hasher) Verify(hash, password string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("argon2hasher: not an argon2id hash")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("argon2hasher: unknown version")
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || t == 0 || p == 0 {
		return false, errors.New("argon2hasher: bad parameters")
	}
	salt, err := enc.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("argon2hasher: bad salt")
	}
	want, err := enc.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errors.New("argon2hasher: bad key")
	}
	var got []byte
	h.work(func() { got = argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want))) })
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
