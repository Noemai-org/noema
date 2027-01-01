package main

// EXE-15, SEC-21 qualsig (REQ-OPS-006, REQ-SEC-005; INV-29, INV-34, AGENT-16; A1024, A1046, A2010, A2012-style): the production loader of the connector qualification keys is qualsig.Load over a directory of
// PUBLIC keys (qualification.ed25519.<N>.pub). The core holds the verifying half only: what it loads can verify a record's signature and has no way to make one, and a private key in
// its directory is refused, not skipped. SYNTHETIC keys.

import (
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// qualKeys makes a SYNTHETIC private ring the way the deploy step does, and the public directory the core is given: the .pub of each key, nothing else.
func qualKeys(t *testing.T) (ring *signing.Ring, privDir, pubDir string) {
	t.Helper()
	privDir, pubDir = t.TempDir(), t.TempDir()
	p := filepath.Join(privDir, "qualification.ed25519.1.key")
	if err := os.WriteFile(p, []byte(strings.Repeat("a1", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
	ring, err := signing.LoadRing(qualsig.Identity, privDir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	pub := ring.PublicKeys()["qualification.ed25519.1"]
	q := filepath.Join(pubDir, "qualification.ed25519.1.pub")
	if err := os.WriteFile(q, []byte(hex.EncodeToString(pub)+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(q, 0o444); err != nil {
		t.Fatal(err)
	}
	return ring, privDir, pubDir
}

func TestTheProductionQualificationKeyLoaderRefusesADirectoryWithNoKeys(t *testing.T) { // INV-29
	d := productionDeps()
	if d.LoadQualKeys == nil {
		t.Fatal("no production qualification key loader")
	}
	if v, err := d.LoadQualKeys(t.TempDir(), 1); err == nil || v != nil {
		t.Fatalf("an empty key directory gave a verifier %v, error %v", v != nil, err)
	}
	if v, err := d.LoadQualKeys(t.TempDir()+"/absent", 1); err == nil || v != nil {
		t.Fatalf("an absent directory gave a verifier %v, error %v", v != nil, err)
	}
}

func TestTheProductionQualificationLoaderRefusesAPrivateKeyAndTheOldHMACRing(t *testing.T) { // A2010, A2012-style: the core holds no private key
	_, priv, pub := qualKeys(t)
	if v, err := productionDeps().LoadQualKeys(priv, 1); err == nil || v != nil {
		t.Fatalf("the private ring was loaded as the core's keys (%v)", err)
	}
	if err := os.WriteFile(filepath.Join(pub, "qualification.ed25519.2.key"), []byte(strings.Repeat("b2", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if v, err := productionDeps().LoadQualKeys(pub, 2); err == nil || v != nil {
		t.Fatalf("a private key beside the public ones was tolerated (%v)", err)
	}
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, "qualification.hmac.1.key"), []byte(strings.Repeat("a1", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if v, err := productionDeps().LoadQualKeys(old, 1); err == nil || v != nil {
		t.Fatalf("the old HMAC ring was loaded as the core's keys (%v)", err)
	}
}

func TestTheProductionQualificationRingVerifiesWhatTheOpsSignerSealed(t *testing.T) { // A1024, A2010
	ring, _, pub := qualKeys(t)
	v, err := productionDeps().LoadQualKeys(pub, 1)
	if err != nil || v == nil {
		t.Fatalf("load: %v", err)
	}
	ks, err := ring.SignerFor(signing.QualificationTag) // bound to the qualification tag (A2390b)
	if err != nil {
		t.Fatal(err)
	}
	s, err := sign.New(ks, ring.PublicKeys()[ks.KeyID()])
	if err != nil {
		t.Fatal(err)
	}
	lag := int64(120)
	raw, err := s.Seal(context.Background(), "ten_aa", contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "x-conn", Command: "x.cmd", Tier: contracts.ConnectorQualificationRecordV1TierA, QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if q, err := connector.FromSigned(v, "ten_aa", raw, "x-conn", "x.cmd"); err != nil || q.Tier != connector.TierA {
		t.Fatalf("the sealed record did not verify: %+v %v", q, err)
	}
	if _, err := connector.FromSigned(v, "ten_bb", raw, "x-conn", "x.cmd"); err == nil {
		t.Fatal("a record sealed for another tenant verified")
	}
	if _, err := connector.FromSigned(v, "ten_aa", []byte(strings.Replace(string(raw), `"tier":"A"`, `"tier":"B"`, 1)), "x-conn", "x.cmd"); err == nil {
		t.Fatal("a record changed after sealing verified")
	}
}
