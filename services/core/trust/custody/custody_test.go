// SEC-20 (P2 slice 2; REQ-SEC-005, REQ-EXE-001; INV-03, INV-29; SoT §47.4; SYNTHETIC keys, AGENT-25). Written before the custody exists: the one place Trust opens its private
// signing keys. It hands out a Signer and publishes the public halves into the directory that Execution and Outcome read, and it refuses to start when the two do not agree.
package custody_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
	"github.com/Noemai-org/noema/services/core/trust/custody"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func seedHex(v int) string {
	s := sha256.Sum256([]byte(fmt.Sprintf("SYNTHETIC trust signing seed %d (AGENT-25)", v)))
	return hex.EncodeToString(s[:])
}

func mountKeys(t *testing.T, versions ...int) string {
	t.Helper()
	dir := t.TempDir()
	for _, v := range versions {
		p := filepath.Join(dir, fmt.Sprintf("trust.ed25519.%d.key", v))
		if err := os.WriteFile(p, []byte(seedHex(v)+"\n"), 0o400); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, 0o400); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var canon = []byte(`{"grant_id":"grt_1","tenant_id":"ten_demo"}`)

func authorises(t *testing.T, s grants.Signer, reg sigverify.Authoriser) error {
	t.Helper()
	msg, _ := sigverify.SigningMessage(sigverify.GrantV1, canon)
	sig, err := s.Sign(context.Background(), msg)
	if err != nil {
		t.Fatal(err)
	}
	return reg.Authorise(sigverify.Signed{Kind: sigverify.GrantV1, Tenant: "ten_demo", KeyID: s.KeyID(), Value: sig, Canon: canon})
}

// REQ-EXE-001: what Trust signs is what a registry built from the public directory alone accepts. The directory is written by Open, holds public keys only, and is read-only to others.
func TestOpenPublishesWhatTheDirectoryVerifies(t *testing.T) {
	signDir, pubDir := mountKeys(t, 1), t.TempDir()
	c, err := custody.Open(context.Background(), custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := keydir.Load("trust", pubDir, keydir.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := authorises(t, c.Signer(), reg); err != nil {
		t.Fatal(err)
	}
	if c.Signer().KeyID() != "trust.ed25519.1" || c.Signer().Algorithm() != grants.AlgorithmEd25519 {
		t.Fatalf("signer %q %q", c.Signer().KeyID(), c.Signer().Algorithm())
	}
	entries, _ := os.ReadDir(pubDir)
	for _, e := range entries {
		raw, _ := os.ReadFile(filepath.Join(pubDir, e.Name()))
		if strings.Contains(string(raw), seedHex(1)) || !strings.HasSuffix(e.Name(), ".pub") {
			t.Errorf("the public directory holds %s", e.Name())
		}
		if info, _ := e.Info(); info.Mode().Perm()&0o022 != 0 {
			t.Errorf("%s is writable by group or world: %v", e.Name(), info.Mode())
		}
	}
}

func TestOpenIsIdempotentAndNeverOverwritesAPublicKey(t *testing.T) {
	signDir, pubDir := mountKeys(t, 1), t.TempDir()
	opt := custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 1}
	if _, err := custody.Open(context.Background(), opt); err != nil {
		t.Fatal(err)
	}
	if _, err := custody.Open(context.Background(), opt); err != nil {
		t.Fatalf("a second start: %v", err)
	}
	// Another key under the same ID in the public directory is a mismatch: Execution would verify against a key Trust does not sign with.
	p := filepath.Join(pubDir, "trust.ed25519.1.pub")
	other := strings.Repeat("ab", 32)
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(other+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	if _, err := custody.Open(context.Background(), opt); err == nil {
		t.Fatal("a public directory that disagrees with the signing key started")
	}
	if got, _ := os.ReadFile(p); string(got) != other+"\n" {
		t.Fatal("Open overwrote the file it refused")
	}
}

// REQ-SEC-005: a rotation. The newest key signs; the older key's public half stays active and verifies until it is retired.
func TestARotationOverlap(t *testing.T) {
	signDir, pubDir := mountKeys(t, 1, 2), t.TempDir()
	c, err := custody.Open(context.Background(), custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	if c.Signer().KeyID() != "trust.ed25519.2" {
		t.Fatalf("signing key %q", c.Signer().KeyID())
	}
	reg, err := keydir.Load("trust", pubDir, keydir.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := authorises(t, c.Signer(), reg); err != nil {
		t.Fatal(err)
	}
}

// SoT §47.4 (revocation and retirement): the signing key may not be one the archive has retired or revoked, and a revoked older key stops authorising at once.
func TestTheArchiveStopsAStart(t *testing.T) {
	archive := func(id string, status, extra string, v int) string {
		return fmt.Sprintf(`{"key_id":%q,"public_key":%q,"status":%q%s}`+"\n", id, pubOf(t, v), status, extra)
	}
	for name, st := range map[string]struct{ status, extra string }{"retired": {"RETIRED", ""}, "revoked": {"REVOKED", `,"compromised_since":"2026-12-01T00:00:00Z"`}} {
		signDir, pubDir := mountKeys(t, 1), t.TempDir()
		opt := custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 1}
		if _, err := custody.Open(context.Background(), opt); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pubDir, "archive.jsonl"), []byte(archive("trust.ed25519.1", st.status, st.extra, 1)), 0o444); err != nil {
			t.Fatal(err)
		}
		if _, err := custody.Open(context.Background(), opt); err == nil {
			t.Errorf("%s: the signing key is in the archive and Trust started", name)
		}
	}
	// The newest key signs and the archive revokes it while the older key is still active: the directory loads, but what Trust signs does not verify, so Trust does not start (the probe).
	signDir, pubDir := mountKeys(t, 1, 2), t.TempDir()
	opt2 := custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 2}
	if _, err := custody.Open(context.Background(), opt2); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "archive.jsonl"), []byte(archive("trust.ed25519.2", "REVOKED", `,"compromised_since":"2026-12-01T00:00:00Z"`, 2)), 0o444); err != nil {
		t.Fatal(err)
	}
	if _, err := custody.Open(context.Background(), opt2); err == nil {
		t.Error("the signing key is revoked in the archive, the older key is still active, and Trust started")
	}
	// The older key of a rotation is revoked while the newer one signs: Trust starts, and the old key authorises nothing.
	signDir, pubDir = mountKeys(t, 1, 2), t.TempDir()
	opt := custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 2}
	if _, err := custody.Open(context.Background(), opt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "archive.jsonl"), []byte(archive("trust.ed25519.1", "REVOKED", `,"compromised_since":"2026-12-01T00:00:00Z"`, 1)), 0o444); err != nil {
		t.Fatal(err)
	}
	c, err := custody.Open(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := keydir.Load("trust", pubDir, keydir.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := authorises(t, c.Signer(), reg); err != nil {
		t.Fatalf("the newer key: %v", err)
	}
}

func TestBadOptionsAreRefused(t *testing.T) {
	signDir := mountKeys(t, 1)
	pubDir := t.TempDir()
	for name, o := range map[string]custody.Options{
		"no signing dir":       {PublicDir: pubDir, MaxActive: 1},
		"no public dir":        {SigningDir: signDir, MaxActive: 1},
		"no overlap":           {SigningDir: signDir, PublicDir: pubDir},
		"one directory":        {SigningDir: signDir, PublicDir: signDir, MaxActive: 1},
		"a missing public dir": {SigningDir: signDir, PublicDir: filepath.Join(pubDir, "absent"), MaxActive: 1},
		"a missing key dir":    {SigningDir: filepath.Join(pubDir, "absent"), PublicDir: pubDir, MaxActive: 1},
	} {
		if _, err := custody.Open(context.Background(), o); err == nil {
			t.Errorf("%s: opened", name)
		}
	}
}

// AGENT-13: an error never holds a seed.
func TestAnErrorNeverHoldsASeed(t *testing.T) {
	signDir, pubDir := mountKeys(t, 1), t.TempDir()
	if err := os.WriteFile(filepath.Join(pubDir, "archive.jsonl"), []byte("not json\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	_, err := custody.Open(context.Background(), custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 1})
	if err == nil || strings.Contains(err.Error(), seedHex(1)) {
		t.Fatalf("err %v", err)
	}
}

func pubOf(t *testing.T, v int) string {
	t.Helper()
	dir, pub := mountKeys(t, v), t.TempDir()
	if _, err := custody.Open(context.Background(), custody.Options{SigningDir: dir, PublicDir: pub, MaxActive: 1}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(pub, fmt.Sprintf("trust.ed25519.%d.pub", v)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

// Two starts at once, each with its own key, over one public directory: exactly one of them wins the name and the other refuses, and the file holds the winner's key (the file is linked into
// place, never replaced). SoT §47.4: Execution must never verify against a key that Trust does not sign with.
func TestTwoStartsWithDifferentKeysOverOnePublicDirectoryNeverOverwriteEachOther(t *testing.T) {
	for round := 0; round < 40; round++ {
		pubDir := t.TempDir()
		a, b := mountKeys(t, 1), t.TempDir()
		if err := os.WriteFile(filepath.Join(b, "trust.ed25519.1.key"), []byte(seedHex(9)+"\n"), 0o400); err != nil {
			t.Fatal(err)
		}
		errs := make(chan error, 2)
		start := make(chan struct{})
		for _, dir := range []string{a, b} {
			go func() {
				<-start
				_, err := custody.Open(context.Background(), custody.Options{SigningDir: dir, PublicDir: pubDir, MaxActive: 1})
				errs <- err
			}()
		}
		close(start)
		e1, e2 := <-errs, <-errs
		if wins := b2i(e1 == nil) + b2i(e2 == nil); wins != 1 {
			t.Fatalf("round %d: %d starts won (%v, %v): exactly one may win the public file", round, wins, e1, e2)
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// A public file that is a link (to a file that holds the right key) is refused: a link in the public directory could be repointed after the check.
func TestALinkedPublicFileStopsAStart(t *testing.T) {
	signDir, pubDir := mountKeys(t, 1), t.TempDir()
	good := t.TempDir()
	if _, err := custody.Open(context.Background(), custody.Options{SigningDir: signDir, PublicDir: good, MaxActive: 1}); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(good, "trust.ed25519.1.pub"), filepath.Join(pubDir, "trust.ed25519.1.pub")); err != nil {
		t.Fatal(err)
	}
	if _, err := custody.Open(context.Background(), custody.Options{SigningDir: signDir, PublicDir: pubDir, MaxActive: 1}); err == nil {
		t.Fatal("a linked public file was accepted")
	}
}
