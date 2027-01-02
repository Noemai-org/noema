// Package custody is the one place Trust opens its private signing keys (SEC-20; REQ-SEC-005, REQ-EXE-001; INV-03, INV-29; SoT §47.4, F-5).
//
// Open loads the keys of the identity trust from the signing directory (trust/grants/trustkey, the file backend), publishes their public halves into the public directory, reads that
// directory back the way Execution and Outcome read it (platform/sigverify/keydir), and refuses to start unless what Trust signs verifies through it. So a mis-mounted signing
// directory, a public directory that names another key, and a signing key that the archive has retired or revoked each stop the process before anything is signed.
//
// What it hands out is a grants.Signer: sign by key ID and nothing else. The private keys are never in PostgreSQL, a log, a trace or a fixture, and never in a value the caller can read.
// Only package trust may import trustkey (the lint rule signing-key-import), so the composition root calls Open and passes the Signer to Trust's issuer and Decision Record writer
// alone; Execution and Outcome are built from the public directory (keydir.Load) and from nothing else.
//
// Honest limit (SoT §47.4): Trust and Execution share a process and an OS user in the POC. This guards against bugs, miswiring and a compromised module and gives attribution; it does not
// defend against a full compromise of the core process. Real isolation (separate processes or a signing service) is a later decision, behind the same Signer interface.
//
// May import: the standard library, platform/sigverify and its keydir, trust/grants and its trustkey. Must never: return a key; write anything but a public key; overwrite a public key file.
package custody

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/trustkey"
)

// publicFileMode is the mode of a published public key: read by anyone, written by no one (keydir refuses a file the group or the world can write).
const publicFileMode = os.FileMode(syscall.S_IRUSR | syscall.S_IRGRP | syscall.S_IROTH)

// maxPublicFile is the most readExisting reads: the key in hex, a newline, and one byte more to see that the file is longer than a key file.
var maxPublicFile = int64(hex.EncodedLen(ed25519.PublicKeySize)) + 1 + 1

// ErrCustody marks a custody that cannot be opened. An error that wraps it never holds a key.
var ErrCustody = errors.New("custody: Trust's signing keys cannot be opened")

// Options names the two directories and the rotation overlap, all required with no default (AGENT-16).
type Options struct {
	// SigningDir holds trust.ed25519.<N>.key, mode 0400: Trust's alone.
	SigningDir string
	// PublicDir holds trust.ed25519.<N>.pub and archive.jsonl: what Execution and Outcome read. Open writes the public files; the archive is the operator's (docs/security/key-management.md).
	PublicDir string
	// MaxActive is how many keys may be mounted at once: the rotation overlap, one or two in practice.
	MaxActive int
}

// Custody holds Trust's signing identity.
type Custody struct {
	ring *trustkey.Ring
}

// Open loads the signing keys, publishes their public halves and checks the round trip.
func Open(ctx context.Context, opt Options) (*Custody, error) {
	if opt.SigningDir == "" || opt.PublicDir == "" || opt.MaxActive < 1 {
		return nil, fmt.Errorf("%w: both directories and the rotation overlap are required", ErrCustody)
	}
	if same(opt.SigningDir, opt.PublicDir) {
		return nil, fmt.Errorf("%w: the signing directory and the public directory are one directory", ErrCustody)
	}
	ring, err := trustkey.Load(opt.SigningDir, trustkey.Options{MaxActive: opt.MaxActive})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCustody, err)
	}
	pubs := ring.Public()
	ids := make([]string, 0, len(pubs))
	for id := range pubs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := publish(opt.PublicDir, id, pubs[id]); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrCustody, err)
		}
	}
	reg, err := keydir.Load(trustkey.Identity, opt.PublicDir, keydir.Options{MaxActive: opt.MaxActive})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCustody, err)
	}
	if err := probe(ctx, ring, reg); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCustody, err)
	}
	return &Custody{ring: ring}, nil
}

// Signer is the signing handle Trust's issuer and Decision Record writer use. It signs by key ID and can do nothing else.
func (c *Custody) Signer() grants.Signer { return c.ring }

// probeCanon is a body that names a tenant no real tenant has, so a signature made for the probe is never a signature of anything real.
var probeCanon = []byte(`{"tenant_id":"ten_probe"}`)

// probe signs a grant-shaped message with the signing key and verifies it as the live path would, through the public directory alone. The signature is thrown away.
func probe(ctx context.Context, s grants.Signer, reg sigverify.Authoriser) error {
	msg, err := sigverify.SigningMessage(sigverify.GrantV1, probeCanon)
	if err != nil {
		return err
	}
	sig, err := s.Sign(ctx, msg)
	if err != nil {
		return errors.New("the signing key cannot sign")
	}
	if err := reg.Authorise(sigverify.Signed{Kind: sigverify.GrantV1, Tenant: "ten_probe", KeyID: s.KeyID(), Value: sig, Canon: probeCanon}); err != nil {
		return fmt.Errorf("what Trust signs does not verify through the public directory (the key %s is absent, retired, revoked or another key): %w", s.KeyID(), err)
	}
	return nil
}

// publish writes the public half of a key as dir/<id>.pub (mode 0444) unless the file exists, and refuses a file that holds another key. It never overwrites: the file is made under
// a temporary name and linked into place, which fails when the name is taken, so two starts at once cannot replace each other's file.
func publish(dir, id string, pub ed25519.PublicKey) error {
	want := hex.EncodeToString(pub) + "\n"
	path := filepath.Join(dir, id+".pub")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return errors.New("the public directory does not exist")
	}
	if existing, err := readExisting(path); err == nil {
		if strings.TrimSuffix(existing, "\n") != strings.TrimSuffix(want, "\n") { // a file without its final newline is the same key
			return fmt.Errorf("the public file of %s holds another key than the signing key", id)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the public file of %s cannot be read", id)
	}
	tmp, err := os.CreateTemp(dir, ".publish-*")
	if err != nil {
		return errors.New("the public directory is not writable")
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }() // the temporary name goes whether the link succeeds or not
	if _, err := tmp.WriteString(want); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("the public file of %s cannot be written", id)
	}
	if err := tmp.Chmod(publicFileMode); err != nil { // #nosec G302 -- the public file of a key, readable by the verifiers on purpose (publicFileMode); it holds no private key
		_ = tmp.Close()
		return fmt.Errorf("the public file of %s cannot be made read-only", id)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("the public file of %s cannot be written", id)
	}
	return putInPlace(tmpName, path, id, want)
}

// putInPlace links the finished temporary file to its public name. The link fails when the name is taken, so an existing public file is never replaced; a file that appeared since the
// check (another start won) is accepted only if it holds the same key. It is its own function so a test can drive the race window without depending on goroutine timing.
func putInPlace(tmpName, path, id, want string) error {
	if err := os.Link(tmpName, path); err != nil {
		if errors.Is(err, os.ErrExist) { // another start won the race: its file must hold the same key
			if existing, rerr := readExisting(path); rerr == nil && strings.TrimSuffix(existing, "\n") == strings.TrimSuffix(want, "\n") {
				return nil
			}
			return fmt.Errorf("the public file of %s holds another key than the signing key", id)
		}
		return fmt.Errorf("the public file of %s cannot be put in place", id)
	}
	return nil
}

// readExisting reads a regular public file without following a link; the content is at most one key and a newline.
func readExisting(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) // #nosec G304 -- the path is the operator-named public key file; it is opened O_NOFOLLOW (a link is refused), O_NONBLOCK, and only a regular file is read, at most maxPublicFile bytes; no owner or mode check is made, the file is public
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // read-only
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxPublicFile))
	return string(raw), err
}

// same reports whether two paths name one directory.
func same(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	if errA == nil && errB == nil {
		return os.SameFile(ia, ib)
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
