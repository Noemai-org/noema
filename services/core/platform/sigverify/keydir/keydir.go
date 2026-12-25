// Package keydir builds the verifying registry of one signing identity from a directory of public keys (SEC-20; REQ-SEC-005, REQ-AUD-006, REQ-EXE-001; INV-03; SoT §47.4, F-5).
//
// This is all Execution and Outcome hold of Trust: public keys. The directory has two kinds of file.
//
//   - `<identity>.ed25519.<N>.pub`: an ACTIVE verifying key, 64 lower-case hex characters of the public key and an optional final newline. At most MaxActive of them (the rotation
//     overlap), and at least one.
//   - `archive.jsonl`: the append-only archive of retired and revoked public keys, one JSON object per line: {"key_id", "public_key", "status": "RETIRED"|"REVOKED",
//     "retired_at" (optional), "compromised_since" (required for REVOKED, absent for RETIRED)}. A key is retired once and may later be revoked; nothing goes back. Every other shape of
//     the file is refused whole. A key in the archive is never ACTIVE, even when its `.pub` file is still mounted: the archive wins, so a forgotten file cannot keep a revoked key
//     authorising. Retired keys stay in the registry, so old material still verifies in replay and audit, and they authorise nothing new.
//
// Every file is a regular file, not a link, owned by the process's user or root, and not writable by its group or anyone: whoever can write a public key chooses what Execution accepts.
// A `*.key` file (a private key) in this directory is refused, not skipped, so a private key in a public directory is noticed. Nothing here signs, and nothing here can read a private key.
//
// May import: the standard library, platform/crypto and platform/sigverify. Must never: sign; read a private key; fall back to a default key; accept a file the group or the world can write.
package keydir

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// ErrKeyDir marks a directory that cannot be used. An error that wraps it never holds a key.
var ErrKeyDir = errors.New("keydir: the public key directory is not usable")

// ErrDuplicatePublicKey marks a directory in which one public key stands under two key IDs, mounted or archived, in any state. It wraps ErrKeyDir, names the key IDs and never a key.
// Otherwise the holder of a retired or revoked key could keep a valid ACTIVE ID (SEC-20e; REQ-SEC-005, INV-03).
var ErrDuplicatePublicKey = fmt.Errorf("%w: one public key stands under two key IDs", ErrKeyDir)

// The limits are fixed: a public file is one key and a newline; the archive is a few thousand short lines at most.
const (
	archiveName     = "archive.jsonl"
	pubFileBytes    = 2*ed25519.PublicKeySize + 1
	maxArchiveBytes = 1 << 20
	maxArchiveLines = 4096
)

var (
	identityRe = regexp.MustCompile(`^[a-z][a-z-]*$`)
	hexKeyRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Options says how many active public keys may be mounted at once: the rotation overlap (REQ-SEC-005). There is no default (AGENT-16).
type Options struct{ MaxActive int }

type archived struct {
	pub    ed25519.PublicKey
	status sigverify.Status
	since  time.Time
}

// Load builds the registry of identity from dir.
func Load(identity, dir string, opt Options) (*sigverify.Registry, error) {
	if opt.MaxActive < 1 {
		return nil, fmt.Errorf("%w: the rotation overlap must be at least one key", ErrKeyDir)
	}
	if !identityRe.MatchString(identity) {
		return nil, fmt.Errorf("%w: the identity is not a service identity", ErrKeyDir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: the directory cannot be read", ErrKeyDir)
	}
	pubRe := regexp.MustCompile(`^` + regexp.QuoteMeta(identity) + `\.ed25519\.([1-9][0-9]{0,5})\.pub$`)
	active := map[string]ed25519.PublicKey{}
	var archive []byte
	hasArchive := false
	for _, e := range entries {
		name := e.Name()
		switch {
		case name == archiveName:
			if archive, err = readPublic(filepath.Join(dir, name), maxArchiveBytes); err != nil {
				return nil, fmt.Errorf("%w: %q: %w", ErrKeyDir, name, err)
			}
			hasArchive = true
		case strings.HasSuffix(name, ".key"):
			return nil, fmt.Errorf("%w: %q is a private key file; a public directory holds no private key", ErrKeyDir, name)
		case strings.HasSuffix(name, ".pub"):
			m := pubRe.FindStringSubmatch(name)
			if m == nil {
				return nil, fmt.Errorf("%w: %q is not named %s.ed25519.<version>.pub", ErrKeyDir, name, identity)
			}
			raw, err := readPublic(filepath.Join(dir, name), pubFileBytes)
			if err != nil {
				return nil, fmt.Errorf("%w: %q: %w", ErrKeyDir, name, err)
			}
			pub, err := parsePublic(strings.TrimSuffix(string(raw), "\n"))
			if err != nil {
				return nil, fmt.Errorf("%w: %q: %w", ErrKeyDir, name, err)
			}
			active[identity+".ed25519."+m[1]] = pub
		}
	}
	if len(active) > opt.MaxActive {
		return nil, fmt.Errorf("%w: %d active keys; at most %d may be mounted", ErrKeyDir, len(active), opt.MaxActive)
	}
	var old map[string]archived
	if hasArchive {
		if old, err = parseArchive(identity, archive); err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrKeyDir, archiveName, err)
		}
	}
	keys := make([]sigverify.Key, 0, len(active)+len(old))
	for id, a := range old {
		if pub, mounted := active[id]; mounted {
			if !pub.Equal(a.pub) {
				return nil, fmt.Errorf("%w: the archive names another public key for the mounted key %s", ErrKeyDir, id)
			}
			delete(active, id) // the archive wins
		}
		keys = append(keys, sigverify.Key{ID: id, Algorithm: sigverify.Ed25519, Public: a.pub, Status: a.status, CompromisedSince: a.since})
	}
	if len(active) == 0 {
		return nil, fmt.Errorf("%w: no active key: nothing could be verified for the live path", ErrKeyDir)
	}
	for id, pub := range active {
		keys = append(keys, sigverify.Key{ID: id, Algorithm: sigverify.Ed25519, Public: pub, Status: sigverify.StatusActive})
	}
	if err := refuseSharedPublicKey(keys); err != nil {
		return nil, err
	}
	reg, err := sigverify.NewRegistry(keys)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeyDir, err)
	}
	return reg, nil
}

// refuseSharedPublicKey fails closed when two key IDs hold equal public key bytes, in any state: mounted or archived, active, retired or revoked. The error names the IDs in order, never a key.
func refuseSharedPublicKey(keys []sigverify.Key) error {
	byKey := map[string]string{}
	sorted := append([]sigverify.Key(nil), keys...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for _, k := range sorted {
		if first, dup := byKey[string(k.Public)]; dup {
			return fmt.Errorf("%w: %s and %s", ErrDuplicatePublicKey, first, k.ID)
		}
		byKey[string(k.Public)] = k.ID
	}
	return nil
}

// parsePublic reads 64 lower-case hex characters that are a usable public key (not of small order, canonically encoded).
func parsePublic(text string) (ed25519.PublicKey, error) {
	if !hexKeyRe.MatchString(text) {
		return nil, errors.New("does not hold one public key of 64 lower-case hex characters")
	}
	raw, err := hex.DecodeString(text)
	if err != nil {
		return nil, errors.New("does not hold a hex public key")
	}
	pub := ed25519.PublicKey(raw)
	if !crypto.UsableEd25519PublicKey(pub) {
		return nil, errors.New("is not a usable Ed25519 public key")
	}
	return pub, nil
}

// line is one entry of the archive. The decoder refuses any other member.
type line struct {
	KeyID            string  `json:"key_id"`
	PublicKey        string  `json:"public_key"`
	Status           string  `json:"status"`
	RetiredAt        *string `json:"retired_at"`
	CompromisedSince *string `json:"compromised_since"`
}

// parseArchive reads the archive whole or refuses it whole. The rules: the file is empty or ends in a newline; no line is blank, has a carriage return or a NUL, repeats a member or carries
// one this loader does not know; a key's first line is RETIRED or REVOKED, its only later line is a REVOKED after a RETIRED, with the same public key; a REVOKED line carries
// compromised_since and a RETIRED one does not; every time is UTC.
func parseArchive(identity string, raw []byte) (map[string]archived, error) {
	out := map[string]archived{}
	if len(raw) == 0 {
		return out, nil
	}
	if bytes.IndexByte(raw, 0) >= 0 || bytes.IndexByte(raw, '\r') >= 0 {
		return nil, errors.New("holds a NUL or a carriage return")
	}
	if raw[len(raw)-1] != '\n' {
		return nil, errors.New("does not end in a newline")
	}
	idRe := regexp.MustCompile(`^` + regexp.QuoteMeta(identity) + `\.ed25519\.([1-9][0-9]{0,5})$`)
	lines := bytes.Split(raw[:len(raw)-1], []byte("\n"))
	if len(lines) > maxArchiveLines {
		return nil, fmt.Errorf("holds more than %d lines", maxArchiveLines)
	}
	for n, l := range lines {
		if err := entry(idRe, l, out); err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}
	}
	return out, nil
}

func entry(idRe *regexp.Regexp, raw []byte, out map[string]archived) error {
	if len(raw) == 0 {
		return errors.New("is blank")
	}
	if err := noRepeatedMembers(raw); err != nil {
		return err
	}
	var l line
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&l); err != nil {
		return errors.New("is not a JSON object of the archive's members")
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("has data after the object")
	}
	if !idRe.MatchString(l.KeyID) {
		return errors.New("names a key ID of another identity, algorithm or form")
	}
	pub, err := parsePublic(l.PublicKey)
	if err != nil {
		return fmt.Errorf("public_key %w", err)
	}
	if l.RetiredAt != nil {
		if _, err := utc(*l.RetiredAt); err != nil {
			return fmt.Errorf("retired_at: %w", err)
		}
	}
	prev, seen := out[l.KeyID]
	switch l.Status {
	case "RETIRED":
		if l.CompromisedSince != nil {
			return errors.New("a retired key has no compromised_since")
		}
		if seen {
			return errors.New("a key is retired once, and a revoked key is never retired")
		}
		out[l.KeyID] = archived{pub: pub, status: sigverify.StatusRetired}
	case "REVOKED":
		if l.CompromisedSince == nil {
			return errors.New("a revoked key needs compromised_since")
		}
		since, err := utc(*l.CompromisedSince)
		if err != nil {
			return fmt.Errorf("compromised_since: %w", err)
		}
		if seen && (prev.status != sigverify.StatusRetired || !prev.pub.Equal(pub)) {
			return errors.New("a key is revoked once, after a retirement of the same public key at most")
		}
		out[l.KeyID] = archived{pub: pub, status: sigverify.StatusRevoked, since: since}
	default:
		return errors.New("status is RETIRED or REVOKED: an archived key is never active")
	}
	return nil
}

// utc parses an RFC 3339 time that is written in UTC with the Z suffix.
func utc(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil || !strings.HasSuffix(s, "Z") {
		return time.Time{}, errors.New("is not an RFC 3339 time in UTC")
	}
	return t.UTC(), nil
}

// noRepeatedMembers refuses an object that repeats a member name: a decoder into a struct keeps the last, and a reader of the archive elsewhere may keep the first.
func noRepeatedMembers(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if d, ok := tok.(json.Delim); err != nil || !ok || d != '{' {
		return errors.New("is not a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return errors.New("is not valid JSON")
		}
		name, _ := kt.(string)
		if seen[name] {
			return fmt.Errorf("repeats the member %q", name)
		}
		seen[name] = true
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return errors.New("is not valid JSON")
		}
	}
	return nil
}
