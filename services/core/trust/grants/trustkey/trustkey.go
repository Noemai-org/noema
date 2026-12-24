// Package trustkey is the file backend of Trust's private signing keys (SEC-20; REQ-SEC-005, REQ-SEC-009; INV-03, INV-29; SoT §47.4, F-5).
//
// A key is one file, `trust.ed25519.<version>.key`, holding the 32-byte Ed25519 seed as 64 lower-case hex characters and an optional final newline: a regular file, not a link, owned by
// the process's user, mode 0400 (the checked reader of keyfiles.ReadFile, the one convention every key file of the core follows; execution/signing.LoadRing reads the other identities'
// keys the same way). The directory holds one key, or two during a rotation: the highest version signs, and a retired key is simply not in the directory.
//
// The surface is KMS-shaped: a Ring signs by key ID and hands out public keys; it has no method that returns a seed or a private key, and every printing path (fmt verbs, JSON, slog)
// prints a redacted form. A managed key service later is another implementation of grants.Signer; nothing above this package changes.
//
// May import: the standard library and trust/grants/keyfiles. Only package trust may import this package (the lint rule signing-key-import, SoT §47.4): Execution and Outcome hold public keys only.
//
// Must never: print, log or return a seed or any part of one (an error names the file, never its content); read a path outside the directory it is given; follow a link or block on a special
// file; fall back to a default key, to an environment variable or to a weaker file mode; write a key anywhere (a private key is never in PostgreSQL, a log, a trace or a fixture).
package trustkey

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
)

// Identity is the signing identity of Trust's grants, confirmations and Decision Records: key IDs are trust.ed25519.<N> (SoT §47.4).
const Identity = "trust"

// algorithm is the algorithm name a grants.Signer reports. It is spelled here, not imported, so that this package needs nothing of trust/grants.
const algorithm = "ed25519"

// seedFileBytes is the most a key file may hold: the seed in hex and a newline.
var seedFileBytes = hex.EncodedLen(ed25519.SeedSize) + 1

var (
	nameRe = regexp.MustCompile(`^trust\.ed25519\.([1-9][0-9]{0,5})\.key$`)
	seedRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

	// ErrKeys marks a key directory that cannot be used. An error that wraps it never holds a seed.
	ErrKeys = errors.New("trustkey: the signing key directory is not usable")

	// ErrDuplicateKey marks two key files that hold one seed (so one public key under two key IDs). It wraps ErrKeys.
	ErrDuplicateKey = fmt.Errorf("%w: one key under two key IDs", ErrKeys)
)

// Options says how many keys may be mounted at once: the rotation overlap (REQ-SEC-005). There is no default (AGENT-16).
type Options struct{ MaxActive int }

type key struct {
	id   string
	priv ed25519.PrivateKey
}

// Ring is the file-backed signing ring of the identity trust, newest key first. It satisfies grants.Signer.
type Ring struct {
	keys []key
}

// Format, String, GoString, LogValue and the marshallers print the redacted form, with the key IDs and nothing else.
func (r Ring) redacted() string {
	ids := make([]string, len(r.keys))
	for i, k := range r.keys {
		ids[i] = k.id
	}
	return "trustkey.Ring{" + strings.Join(ids, ", ") + "; key material redacted}"
}

// Format makes every fmt verb print the redacted form.
func (r Ring) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, r.redacted()) }

// String keeps the ring out of fmt.
func (r Ring) String() string { return r.redacted() }

// GoString keeps the ring out of %#v.
func (r Ring) GoString() string { return r.redacted() }

// LogValue keeps the ring out of slog.
func (r Ring) LogValue() slog.Value { return slog.StringValue(r.redacted()) }

// MarshalText keeps the ring out of encoders.
func (r Ring) MarshalText() ([]byte, error) { return []byte(r.redacted()), nil }

// MarshalJSON keeps the ring out of JSON.
func (r Ring) MarshalJSON() ([]byte, error) { return json.Marshal(r.redacted()) }

// Load reads every `*.key` file of dir (any other file is ignored; a `*.key` file that is not exactly trust.ed25519.<version>.key is an error) and returns the ring. At most opt.MaxActive
// keys may be present; with none there is no signer.
func Load(dir string, opt Options) (*Ring, error) {
	if opt.MaxActive < 1 {
		return nil, fmt.Errorf("%w: the rotation overlap must be at least one key", ErrKeys)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: the directory cannot be read", ErrKeys)
	}
	type versioned struct {
		version int
		k       key
	}
	var found []versioned
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".key") {
			continue
		}
		m := nameRe.FindStringSubmatch(name)
		if m == nil {
			return nil, fmt.Errorf("%w: %q is not named trust.ed25519.<version>.key", ErrKeys, name)
		}
		raw, err := keyfiles.ReadFile(filepath.Join(dir, name), seedFileBytes)
		if err != nil {
			return nil, fmt.Errorf("%w: %q: %w", ErrKeys, name, err)
		}
		seed, err := parseSeed(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %q: %w", ErrKeys, name, err)
		}
		version, _ := strconv.Atoi(m[1]) // the pattern admits only a number of at most six digits
		found = append(found, versioned{version, key{id: Identity + ".ed25519." + m[1], priv: ed25519.NewKeyFromSeed(seed)}})
	}
	switch {
	case len(found) == 0:
		return nil, fmt.Errorf("%w: no signing key: nothing may sign without one", ErrKeys)
	case len(found) > opt.MaxActive:
		return nil, fmt.Errorf("%w: %d keys; at most %d may be active", ErrKeys, len(found), opt.MaxActive)
	}
	// One seed, or one public key, under two key IDs would let the holder of a retired ID sign as the active one: refused before the ring is built (the seed is never named).
	seeds, pubs := make(map[[ed25519.SeedSize]byte]bool, len(found)), make(map[string]bool, len(found))
	for _, f := range found {
		var sd [ed25519.SeedSize]byte
		copy(sd[:], f.k.priv.Seed())
		pub, _ := f.k.priv.Public().(ed25519.PublicKey)
		if seeds[sd] || pubs[string(pub)] {
			return nil, fmt.Errorf("%w: %q holds a key another file already holds", ErrDuplicateKey, f.k.id)
		}
		seeds[sd], pubs[string(pub)] = true, true
	}
	sort.Slice(found, func(i, j int) bool { return found[i].version > found[j].version })
	r := &Ring{keys: make([]key, len(found))}
	for i, f := range found {
		r.keys[i] = f.k
	}
	return r, nil
}

// parseSeed reads 64 lower-case hex characters and at most one final newline. The error never holds the content.
func parseSeed(raw []byte) ([]byte, error) {
	text := strings.TrimSuffix(string(raw), "\n")
	if !seedRe.MatchString(text) {
		return nil, errors.New("does not hold one seed of 64 lower-case hex characters")
	}
	seed, err := hex.DecodeString(text)
	if err != nil {
		return nil, errors.New("does not hold a hex seed")
	}
	return seed, nil
}

// KeyID is the ID of the key that signs: the highest version.
func (r *Ring) KeyID() string {
	if r == nil || len(r.keys) == 0 {
		return ""
	}
	return r.keys[0].id
}

// Algorithm is "ed25519".
func (r *Ring) Algorithm() string { return algorithm }

// ErrNoSigner is returned by a ring that holds no key.
var ErrNoSigner = errors.New("trustkey: there is no signing key")

// Sign signs msg under the newest key and returns the signature as 128 lower-case hex characters.
func (r *Ring) Sign(ctx context.Context, msg []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if r == nil || len(r.keys) == 0 {
		return "", ErrNoSigner
	}
	return hex.EncodeToString(ed25519.Sign(r.keys[0].priv, msg)), nil
}

// Public is a copy of the public half of every key of the ring, by key ID.
func (r *Ring) Public() map[string]ed25519.PublicKey {
	if r == nil {
		return map[string]ed25519.PublicKey{}
	}
	out := make(map[string]ed25519.PublicKey, len(r.keys))
	for _, k := range r.keys {
		pub, _ := k.priv.Public().(ed25519.PublicKey)
		out[k.id] = append(ed25519.PublicKey(nil), pub...)
	}
	return out
}
