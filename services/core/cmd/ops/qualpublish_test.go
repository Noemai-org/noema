package main

// SEC-21 qualsig (A2010; REQ-SEC-005, REQ-OPS-006; INV-29, INV-03; SYNTHETIC keys, AGENT-25): the ops process publishes the PUBLIC half of its qualification signing keys to the directory the core
// reads, the way Trust's custody does for grants: it never overwrites a different key under the same name, it reads the directory back as the core does, and it does not start with a signing key
// that is absent from the directory, archived (retired or revoked) or another key. The core holds public keys only.

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/signing"
)

func TestOpsPublishesThePublicKeyAndNothingElse(t *testing.T) { // A2010
	priv, pub := provKeys(t), t.TempDir()
	s, err := loadQualificationSigner(priv, pub, 1)
	if err != nil || s == nil {
		t.Fatalf("start: %v", err)
	}
	ring, err := signing.LoadRing(qualsig.Identity, priv, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := hex.EncodeToString(ring.PublicKeys()["qualification.ed25519.1"]) + "\n"
	p := filepath.Join(pub, "qualification.ed25519.1.pub")
	got, err := os.ReadFile(p)
	if err != nil || string(got) != want {
		t.Fatalf("the public file is %q (%v)", got, err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o444 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(pub)
	if len(entries) != 1 {
		t.Errorf("%d files in the public directory: only the .pub of each key", len(entries))
	}
	secret, _ := os.ReadFile(filepath.Join(priv, "qualification.ed25519.1.key"))
	if strings.Contains(string(got), strings.TrimSpace(string(secret))) {
		t.Error("the seed is in the public file")
	}
	if _, err := loadQualificationSigner(priv, pub, 1); err != nil { // a restart publishes the same key again
		t.Errorf("a restart: %v", err)
	}
}

func TestOpsRefusesToStartWithAKeyTheCoreWouldNotTrust(t *testing.T) { // A2010, INV-03
	priv := provKeys(t)
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "qualification.ed25519.1.key"), []byte(strings.Repeat("b2", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	ringOther, err := signing.LoadRing(qualsig.Identity, other, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	ringMine, err := signing.LoadRing(qualsig.Identity, priv, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	for name, setup := range map[string]func(dir string){
		"another key under the same name": func(dir string) {
			_ = os.WriteFile(filepath.Join(dir, "qualification.ed25519.1.pub"), []byte(hex.EncodeToString(ringOther.PublicKeys()["qualification.ed25519.1"])+"\n"), 0o444)
		},
		"the key is in the archive as revoked": func(dir string) {
			_ = os.WriteFile(filepath.Join(dir, "archive.jsonl"), []byte(fmt.Sprintf(`{"key_id":"qualification.ed25519.1","public_key":"%s","status":"REVOKED","compromised_since":"2026-12-05T07:00:00Z"}`+"\n", hex.EncodeToString(ringMine.PublicKeys()["qualification.ed25519.1"]))), 0o444)
		},
		"the key is in the archive as retired": func(dir string) {
			_ = os.WriteFile(filepath.Join(dir, "archive.jsonl"), []byte(fmt.Sprintf(`{"key_id":"qualification.ed25519.1","public_key":"%s","status":"RETIRED","retired_at":"2026-12-05T07:00:00Z"}`+"\n", hex.EncodeToString(ringMine.PublicKeys()["qualification.ed25519.1"]))), 0o444)
		},
		"a private key in the public directory": func(dir string) {
			_ = os.WriteFile(filepath.Join(dir, "qualification.ed25519.2.key"), []byte(strings.Repeat("c3", 32)+"\n"), 0o400)
		},
		"a link where the public file goes": func(dir string) {
			_ = os.Symlink(filepath.Join(other, "qualification.ed25519.1.key"), filepath.Join(dir, "qualification.ed25519.1.pub"))
		},
	} {
		pub := t.TempDir()
		setup(pub)
		if s, err := loadQualificationSigner(priv, pub, 2); err == nil || s != nil {
			t.Errorf("%s: ops started", name)
		} else if strings.Contains(err.Error(), strings.Repeat("a1", 32)) || strings.Contains(err.Error(), strings.Repeat("b2", 32)) {
			t.Errorf("%s: the error holds key material", name)
		}
	}
	if s, err := loadQualificationSigner(priv, filepath.Join(t.TempDir(), "missing"), 1); err == nil || s != nil {
		t.Error("ops started with no public directory")
	}
	_ = context.Background
}

// The probe is its own line of defence: with two keys mounted and the NEWEST one archived, the directory still loads (the older key is active), so only a probe signature under the newest key
// shows that the core would refuse what ops is about to sign.
func TestOpsRefusesANewestKeyThatIsArchivedWhileAnOlderOneIsActive(t *testing.T) { // A2010, INV-03
	priv := t.TempDir()
	for _, v := range []string{"1", "2"} {
		seed := strings.Repeat("a1", 32)
		if v == "2" {
			seed = strings.Repeat("b2", 32)
		}
		if err := os.WriteFile(filepath.Join(priv, "qualification.ed25519."+v+".key"), []byte(seed+"\n"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	ring, err := signing.LoadRing(qualsig.Identity, priv, signing.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	pub := t.TempDir()
	line := fmt.Sprintf(`{"key_id":"qualification.ed25519.2","public_key":"%s","status":"RETIRED","retired_at":"2026-12-05T07:00:00Z"}`+"\n", hex.EncodeToString(ring.PublicKeys()["qualification.ed25519.2"]))
	if err := os.WriteFile(filepath.Join(pub, "archive.jsonl"), []byte(line), 0o444); err != nil {
		t.Fatal(err)
	}
	if s, err := loadQualificationSigner(priv, pub, 2); err == nil || s != nil {
		t.Fatalf("ops started with its newest key archived (%v)", err)
	}
}

func TestAPublishedKeyIsNeverOverwrittenByAnotherUnderTheSameName(t *testing.T) { // A2010
	dir := t.TempDir()
	a, b := make([]byte, 32), make([]byte, 32)
	b[0] = 1
	if err := publishPublicKey(dir, "qualification.ed25519.1", a); err != nil {
		t.Fatal(err)
	}
	if err := publishPublicKey(dir, "qualification.ed25519.1", a); err != nil {
		t.Errorf("the same key twice: %v", err)
	}
	if err := publishPublicKey(dir, "qualification.ed25519.1", b); err == nil {
		t.Error("another key was published under the same name")
	}
	got, _ := os.ReadFile(filepath.Join(dir, "qualification.ed25519.1.pub"))
	if string(got) != hex.EncodeToString(a)+"\n" {
		t.Errorf("the file now holds %q", got)
	}
}
