// Package operatorkeys reads, for the commands that verify operator tokens (cmd/ops and cmd/modeinit), the public keys of the operators' identity provider and a list of authentication factors. One reader, so
// that the two commands cannot come to trust different things (TRU-22, EXE-18; REQ-SEC-001, INV-12; AGENT-13: no error carries a path, a name or a value).
package operatorkeys

import (
	"crypto/ecdsa"
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

const fileMaxBytes = 4096

var (
	kidFile = regexp.MustCompile(`\A([A-Za-z0-9][A-Za-z0-9._-]{0,63})\.pem\z`)
	amrRe   = regexp.MustCompile(`\A[A-Za-z0-9._:-]{1,64}\z`)
)

// Load reads one regular file `<kid>.pem` for each key, as a whole: a PKIX ECDSA P-256 public key and nothing else. A directory with no key, a file that is not named for a kid, a link, a directory, a private
// key or a key of another curve is an error: a key is never skipped quietly.
func Load(readDir func(string) ([]fs.DirEntry, error), readFile func(string) ([]byte, error), dir string) (map[string]*ecdsa.PublicKey, error) {
	if readDir == nil || readFile == nil {
		return nil, errors.New("the key reader is not configured")
	}
	entries, err := readDir(dir)
	if err != nil || len(entries) == 0 {
		return nil, errors.New("the directory cannot be read or holds no key")
	}
	keys := map[string]*ecdsa.PublicKey{}
	for _, e := range entries {
		m := kidFile.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			return nil, errors.New("an entry is not a regular file named <kid>.pem")
		}
		info, err := e.Info()
		if err != nil || info.Size() > fileMaxBytes {
			return nil, errors.New("a key file cannot be read within the bound")
		}
		raw, err := readFile(dir + "/" + e.Name())
		if err != nil || len(raw) > fileMaxBytes {
			return nil, errors.New("a key file cannot be read within the bound")
		}
		pub, err := session.ParsePublicKeyPEM(raw)
		if err != nil {
			return nil, errors.New("a key file is not a PKIX ECDSA P-256 public key")
		}
		keys[m[1]] = pub
	}
	return keys, nil
}

// Factors reads a comma-separated list of authentication factors: no empty item, no space, no repeat.
func Factors(raw string) ([]string, bool) {
	items := strings.Split(raw, ",")
	seen := map[string]bool{}
	for _, f := range items {
		if !amrRe.MatchString(f) || seen[f] {
			return nil, false
		}
		seen[f] = true
	}
	return items, true
}
