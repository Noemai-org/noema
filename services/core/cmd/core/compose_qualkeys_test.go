package main

// EXE-15 (REQ-OPS-006, REQ-SEC-005; INV-29, INV-34, AGENT-16; A1024, A1046): the production loader of the connector qualification key ring is qualsig.Load. The core holds the verifying half
// only: the ring it loads can verify a record's signature and has no way to make one. SYNTHETIC keys.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func qualKeyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "qualification.hmac.1.key")
	if err := os.WriteFile(p, []byte(strings.Repeat("a1", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
	return dir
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

func TestTheProductionQualificationRingVerifiesWhatTheOpsSignerSealed(t *testing.T) { // A1024
	dir := qualKeyDir(t)
	v, err := productionDeps().LoadQualKeys(dir, 1)
	if err != nil || v == nil {
		t.Fatalf("load: %v", err)
	}
	s, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	lag := int64(120)
	raw, err := s.Seal(contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "x-conn", Command: "x.cmd", Tier: contracts.ConnectorQualificationRecordV1TierA, QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if q, err := connector.FromSigned(v, raw, "x-conn", "x.cmd"); err != nil || q.Tier != connector.TierA {
		t.Fatalf("the sealed record did not verify: %+v %v", q, err)
	}
	if _, err := connector.FromSigned(v, []byte(strings.Replace(string(raw), `"tier":"A"`, `"tier":"B"`, 1)), "x-conn", "x.cmd"); err == nil {
		t.Fatal("a record changed after sealing verified")
	}
}
