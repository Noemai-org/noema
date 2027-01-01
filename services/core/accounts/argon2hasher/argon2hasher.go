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

	"golang.org/x/crypto/argon2"
)

// Params are the cost of one hash. Memory is in KiB.
type Params struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	SaltBytes   uint32
	KeyBytes    uint32
}

// Hasher implements accounts.PasswordHasher.
type Hasher struct{ p Params }

// New refuses any zero value: the cost is the Founder's.
func New(p Params) (*Hasher, error) {
	if p.MemoryKiB == 0 || p.Iterations == 0 || p.Parallelism == 0 || p.SaltBytes < 16 || p.KeyBytes < 16 {
		return nil, errors.New("argon2hasher: every parameter is a Founder value with no default (salt and key at least 16 bytes)")
	}
	return &Hasher{p: p}, nil
}

var enc = base64.RawStdEncoding

// Hash returns the encoded hash of a password with a fresh salt.
func (h *Hasher) Hash(password string) (string, error) {
	salt := make([]byte, h.p.SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("argon2hasher: entropy: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, h.p.Iterations, h.p.MemoryKiB, h.p.Parallelism, h.p.KeyBytes)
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
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
