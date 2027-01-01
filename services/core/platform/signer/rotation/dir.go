package rotation

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
)

// DirPublisher is the Publisher and the Archive over a public-key directory of platform/sigverify/keydir: a `<id>.pub` file for each active key and an append-only `archive.jsonl`. It writes public keys only and
// never overwrites a file that holds another key, so a re-pointed key reference is caught. One DirPublisher serves one identity and one directory.
type DirPublisher struct {
	identity  string
	dir       string
	maxActive int
	idRe      *regexp.Regexp
}

// NewDirPublisher returns the publisher of identity's directory. maxActive is the rotation overlap the verifiers load it with.
func NewDirPublisher(identity, dir string, maxActive int) (*DirPublisher, error) {
	if !regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(identity) || dir == "" || maxActive < 1 {
		return nil, errors.New(errPrefix + "an identity, a directory and an overlap of at least one are required")
	}
	return &DirPublisher{identity: identity, dir: dir, maxActive: maxActive, idRe: regexp.MustCompile(`^` + regexp.QuoteMeta(identity) + `\.ed25519\.[1-9][0-9]{0,5}$`)}, nil
}

func (d *DirPublisher) path(keyID string) (string, error) {
	if !d.idRe.MatchString(keyID) {
		return "", errors.New(errPrefix + "the key ID is not of this identity")
	}
	return filepath.Join(d.dir, keyID+".pub"), nil
}

// PublicKey reads the public key published under keyID.
func (d *DirPublisher) PublicKey(keyID string) (ed25519.PublicKey, error) {
	p, err := d.path(keyID)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p) // #nosec G304 -- the path is built by d.path from a validated key ID inside the rotation directory the operator names
	if err != nil {
		return nil, errors.New(errPrefix + "the key is not published")
	}
	b, err := hex.DecodeString(strings.TrimSuffix(string(raw), "\n"))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New(errPrefix + "the published key is not a public key")
	}
	return ed25519.PublicKey(b), nil
}

// Publish writes dir/<keyID>.pub (mode 0444) unless it exists. The same key again is harmless; another key under the same ID is refused.
func (d *DirPublisher) Publish(_ context.Context, keyID string, pub ed25519.PublicKey) error {
	p, err := d.path(keyID)
	if err != nil {
		return err
	}
	if len(pub) != ed25519.PublicKeySize {
		return errors.New(errPrefix + "not a public key")
	}
	if have, err := d.PublicKey(keyID); err == nil {
		if have.Equal(pub) {
			return nil
		}
		return errors.New(errPrefix + "the key ID already holds another public key")
	}
	tmp, err := os.CreateTemp(d.dir, ".pub-*")
	if err != nil {
		return errors.New(errPrefix + "cannot write the public key")
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(hex.EncodeToString(pub) + "\n"); err != nil {
		_ = tmp.Close()
		return errors.New(errPrefix + "cannot write the public key")
	}
	if err := tmp.Chmod(0o444); err != nil { // #nosec G302 -- a public key file made read-only (0444) on purpose
		_ = tmp.Close()
		return errors.New(errPrefix + "cannot write the public key")
	}
	if err := tmp.Close(); err != nil {
		return errors.New(errPrefix + "cannot write the public key")
	}
	if err := os.Link(tmp.Name(), p); err != nil { // fails when the name is taken: two publishers cannot replace each other's file
		return errors.New(errPrefix + "cannot place the public key")
	}
	return nil
}

// Visible is true when the directory loads as a verifier would load it and holds exactly pub under keyID, as an active key.
func (d *DirPublisher) Visible(_ context.Context, keyID string, pub ed25519.PublicKey) (bool, error) {
	have, err := d.PublicKey(keyID)
	if err != nil || !have.Equal(pub) {
		return false, nil
	}
	if _, err := keydir.Load(d.identity, d.dir, keydir.Options{MaxActive: d.maxActive}); err != nil {
		return false, fmt.Errorf("%sthe directory does not load: %w", errPrefix, err)
	}
	return true, nil
}

type archiveLine struct {
	KeyID            string  `json:"key_id"`
	PublicKey        string  `json:"public_key"`
	Status           string  `json:"status"`
	RetiredAt        *string `json:"retired_at,omitempty"`
	CompromisedSince *string `json:"compromised_since,omitempty"`
}

func (d *DirPublisher) appendLine(l archiveLine) error {
	raw, err := json.Marshal(l)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(d.dir, "archive.jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644) // #nosec G302 -- the archive holds only public key records (no secret), read by the verifier, so 0644 is intended
	if err != nil {
		return errors.New(errPrefix + "cannot open the archive")
	}
	if _, err := f.Write(append(raw, '\n')); err != nil {
		_ = f.Close()
		return errors.New(errPrefix + "cannot append to the archive")
	}
	return f.Close()
}

func stamp(t time.Time) *string { s := t.UTC().Format(time.RFC3339); return &s }

// Retire appends a RETIRED line and removes the key's file: the archive carries its public half from then on.
func (d *DirPublisher) Retire(_ context.Context, keyID string, pub ed25519.PublicKey, at time.Time) error {
	p, err := d.path(keyID)
	if err != nil {
		return err
	}
	if err := d.appendLine(archiveLine{KeyID: keyID, PublicKey: hex.EncodeToString(pub), Status: "RETIRED", RetiredAt: stamp(at)}); err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New(errPrefix + "cannot unmount the retired key")
	}
	return nil
}

// Revoke appends a REVOKED line with compromised_since, and removes the key's file if it is still mounted.
func (d *DirPublisher) Revoke(_ context.Context, keyID string, pub ed25519.PublicKey, since time.Time) error {
	p, err := d.path(keyID)
	if err != nil {
		return err
	}
	if err := d.appendLine(archiveLine{KeyID: keyID, PublicKey: hex.EncodeToString(pub), Status: "REVOKED", CompromisedSince: stamp(since)}); err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New(errPrefix + "cannot unmount the revoked key")
	}
	return nil
}
