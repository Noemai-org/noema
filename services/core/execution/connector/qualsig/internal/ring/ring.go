// Package ring reads the OLD connector qualification key ring: the HMAC secrets of `qualification.hmac.<version>.key` (A1024). Since A2010 nothing signs with them and nothing authorises with them;
// they exist only so the read-only replay and audit path can still verify a record that was signed before the move to Ed25519. It is internal to qualsig and has no signing function.
package ring

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// IDPrefix begins the identifier of every old qualification key: `qualification.hmac.<version>`; it is what an old record's sig.key_id names.
const IDPrefix = "qualification.hmac."

// secretHexLen is the length of a secret of one SHA-256 block in hex.
const secretHexLen = sha256.Size + sha256.Size

var (
	// ErrKeys marks a key directory that cannot be used. An error names a file, never its content.
	ErrKeys = errors.New("qualification keys: the key directory is not usable")

	nameRe   = regexp.MustCompile(`^qualification\.hmac\.([1-9][0-9]{0,5})\.key$`)
	secretRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// LoadSecrets reads every `*.key` file of dir (any other file is ignored; a `*.key` file that is not exactly `qualification.hmac.<version>.key` is an error) and returns the secrets by key ID. Each is
// opened without following a link, must be a regular file owned by the process's user with mode 0400, and holds 64 lower-case hex characters. At most maxActive keys may be present; none is an
// error. Two keys that share a secret are an error.
func LoadSecrets(dir string, maxActive int) (map[string][]byte, error) {
	if maxActive < 1 {
		return nil, fmt.Errorf("%w: the rotation overlap must be at least one key", ErrKeys)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: the directory cannot be read", ErrKeys)
	}
	out := map[string][]byte{}
	seen := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".key") {
			continue
		}
		m := nameRe.FindStringSubmatch(name)
		if m == nil {
			return nil, fmt.Errorf("%w: %q is not named qualification.hmac.<version>.key", ErrKeys, name)
		}
		raw, err := readKeyFile(filepath.Join(dir, name), secretHexLen+1)
		if err != nil {
			return nil, fmt.Errorf("%w: %q: %w", ErrKeys, name, err)
		}
		text := strings.TrimSuffix(string(raw), "\n")
		if !secretRe.MatchString(text) {
			return nil, fmt.Errorf("%w: %q does not hold one secret of 64 lower-case hex characters", ErrKeys, name)
		}
		secret, err := hex.DecodeString(text)
		if err != nil {
			return nil, fmt.Errorf("%w: %q does not hold a hex secret", ErrKeys, name)
		}
		if seen[text] {
			return nil, fmt.Errorf("%w: two keys share a secret", ErrKeys)
		}
		seen[text] = true
		version, _ := strconv.Atoi(m[1])
		out[IDPrefix+strconv.Itoa(version)] = secret
	}
	switch {
	case len(out) == 0:
		return nil, fmt.Errorf("%w: no key", ErrKeys)
	case len(out) > maxActive:
		return nil, fmt.Errorf("%w: %d keys; at most %d may be present", ErrKeys, len(out), maxActive)
	}
	return out, nil
}
