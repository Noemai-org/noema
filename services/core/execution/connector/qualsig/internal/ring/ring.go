// Package ring is the connector qualification key ring and the signed message (A1024; REQ-OPS-006, REQ-SEC-005; INV-34, INV-29). It is internal to qualsig: qualsig exposes the ring to
// verification only, and qualsig/sign, which only the ops/admin path may import, adds signing.
package ring

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// Domain is the label a connector qualification signature covers (A1024). The signed bytes are the label, one 0x00 byte and the RFC 8785 form of the record without its sig member (A1040; the stored bytes include sig, the
// signature does not cover it), in the form of the decision record's label (noema/decision-record/v3), so no other object's signature verifies as a qualification and the reverse holds.
const Domain = "noema/connector-qualification/v1"

// The two settings of the ring (A1024). Neither has a default: the directory is where the deploy step mounts the keys, and the rotation overlap is a decision (REQ-SEC-005).
const (
	EnvKeyDir       = "NOEMA_QUALIFICATION_KEY_DIR"
	EnvKeyMaxActive = "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE"
)

// IDPrefix begins the identifier of every qualification key: `qualification.hmac.<version>`; it is what a record's sig.key_id names.
const IDPrefix = "qualification.hmac."

// secretHexLen is the length of a secret of one SHA-256 block in hex.
const secretHexLen = sha256.Size + sha256.Size

var (
	// ErrConfig marks a missing or malformed setting. There is no default, so nothing loads and nothing signs.
	ErrConfig = errors.New("qualification keys: the key directory and the rotation overlap must be set")
	// ErrKeys marks a key directory that cannot be used. An error names a file, never its content.
	ErrKeys = errors.New("qualification keys: the key directory is not usable")
	// ErrMessage marks a record that has no signed form: another contract major, or no key id.
	ErrMessage = errors.New("qualification keys: the record has no signed form")

	nameRe   = regexp.MustCompile(`^qualification\.hmac\.([1-9][0-9]{0,5})\.key$`)
	secretRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Ring holds the active keys by identifier. The highest version signs; any of them verifies; a retired key is absent.
type Ring struct {
	keys   *crypto.KeyRing
	newest string
}

// Settings reads the two settings from getenv. A missing, empty or non-positive value is ErrConfig.
func Settings(getenv func(string) string) (dir string, maxActive int, err error) {
	dir = getenv(EnvKeyDir)
	n, convErr := strconv.Atoi(getenv(EnvKeyMaxActive))
	if dir == "" || convErr != nil || n < 1 {
		return "", 0, ErrConfig
	}
	return dir, n, nil
}

// Load reads every `*.key` file of dir (any other file is ignored; a `*.key` file that is not exactly `qualification.hmac.<version>.key` is an error). Each is opened without following a link,
// must be a regular file owned by the process's user with mode 0400, and holds 64 lower-case hex characters. At most maxActive keys may be present; none is an error, so there is no signer.
func Load(dir string, maxActive int) (*Ring, error) {
	if maxActive < 1 {
		return nil, fmt.Errorf("%w: the rotation overlap must be at least one key", ErrConfig)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: the directory cannot be read", ErrKeys)
	}
	type parsed struct {
		version int
		secret  []byte
	}
	var files []parsed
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
		version, _ := strconv.Atoi(m[1])
		files = append(files, parsed{version, secret})
	}
	switch {
	case len(files) == 0:
		return nil, fmt.Errorf("%w: no key: nothing may sign or verify without one", ErrKeys)
	case len(files) > maxActive:
		return nil, fmt.Errorf("%w: %d keys; at most %d may be active", ErrKeys, len(files), maxActive)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].version > files[j].version })
	keys := make(map[string][]byte, len(files))
	seen := map[string]bool{}
	for _, f := range files {
		if seen[string(f.secret)] {
			return nil, fmt.Errorf("%w: two keys share a secret", ErrKeys)
		}
		seen[string(f.secret)] = true
		keys[IDPrefix+strconv.Itoa(f.version)] = f.secret
	}
	return &Ring{keys: crypto.NewKeyRing(keys), newest: IDPrefix + strconv.Itoa(files[0].version)}, nil
}

// Newest is the identifier of the key that signs.
func (r *Ring) Newest() string { return r.newest }

// Sign is the lower-case hex HMAC-SHA-256 of msg under the named active key.
func (r *Ring) Sign(keyID string, msg []byte) (string, error) { return r.keys.SignWith(keyID, msg) }

// Verify checks sig over msg under the named active key; an unknown or retired key is a failure.
func (r *Ring) Verify(keyID string, msg []byte, sig string) bool {
	return r.keys.VerifyWith(keyID, msg, sig)
}

// Message is what a signature covers: Domain, one 0x00 byte, and the RFC 8785 form of the record without its sig member (A1040). The key that signed is named by sig.key_id, outside the signed bytes:
// naming another active key only makes the check fail. Only contract major 1 has a signed form.
func Message(rec contracts.ConnectorQualificationRecordV1) ([]byte, error) {
	if !strings.HasPrefix(string(rec.SchemaVersion), "1.") {
		return nil, ErrMessage
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMessage, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // an integer stays an integer: a float never reaches a signature (INV-21)
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMessage, err)
	}
	delete(doc, "sig")
	canon, err := crypto.CanonicalJSON(doc)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMessage, err)
	}
	return append(append([]byte(Domain), 0), canon...), nil
}
