package connector_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// EXE-15, rulings A953 and A1024 (REQ-EXE-010, REQ-OPS-006; INV-33, INV-34, INV-03; SYNTHETIC keys and records): the caller verifies the record's signature BEFORE FromRecord, and FromSigned is
// where: an unsigned or forged record, and a validly signed record of another connector or command, never become a Qualification.

const keyA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"

func signerAndVerifier(t *testing.T) (*sign.Signer, *qualsig.Verifier) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "qualification.hmac.1.key")
	if err := os.WriteFile(p, []byte(keyA+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
	s, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	v, err := qualsig.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	return s, v
}

func signedRec(tier contracts.ConnectorQualificationRecordV1Tier) contracts.ConnectorQualificationRecordV1 {
	lag := int64(120)
	return contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "x-conn", Command: "x.cmd", Tier: tier, QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{},
		KitRunSha256:      contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	}
}

func TestASignedRecordBecomesAQualification(t *testing.T) { // REQ-EXE-010, A1024
	s, v := signerAndVerifier(t)
	raw, err := s.Seal(signedRec(contracts.ConnectorQualificationRecordV1TierA))
	if err != nil {
		t.Fatal(err)
	}
	q, err := connector.FromSigned(v, raw, "x-conn", "x.cmd")
	if err != nil || q.Tier != connector.TierA {
		t.Fatalf("got %+v %v", q, err)
	}
}

func TestAnUnsignedOrForgedRecordIsRefusedBeforeItsTierIsRead(t *testing.T) { // INV-34, A953: the signature is verified first
	s, v := signerAndVerifier(t)
	raw, err := s.Seal(signedRec(contracts.ConnectorQualificationRecordV1TierC))
	if err != nil {
		t.Fatal(err)
	}
	forged := strings.Replace(string(raw), `"tier":"C"`, `"tier":"A"`, 1)
	if forged == string(raw) {
		t.Fatal("the test did not change the tier")
	}
	unsigned := signedRec(contracts.ConnectorQualificationRecordV1TierA)
	unsigned.Sig = contracts.CommonV1Sig{KeyId: "qualification.hmac.1", Value: strings.Repeat("0", 64)}
	rawUnsigned, err := unsigned.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{
		"a tier C record edited to tier A":  []byte(forged),
		"a record with a made-up signature": rawUnsigned,
		"bytes that are not a record":       []byte(`{"tier":"A"}`),
		"nothing":                           nil,
	} {
		q, err := connector.FromSigned(v, b, "x-conn", "x.cmd")
		if err == nil || q != nil {
			t.Errorf("%s: accepted %+v", name, q)
		}
	}
	if q, err := connector.FromSigned(nil, raw, "x-conn", "x.cmd"); err == nil || q != nil || !errors.Is(err, connector.ErrUnsigned) {
		t.Errorf("no verifier: got %+v %v", q, err)
	}
}

func TestAValidSignedRecordOfAnotherConnectorOrCommandIsRefused(t *testing.T) { // A953, INV-33: a record for another command is not this command's qualification
	s, v := signerAndVerifier(t)
	raw, err := s.Seal(signedRec(contracts.ConnectorQualificationRecordV1TierA))
	if err != nil {
		t.Fatal(err)
	}
	if q, err := connector.FromSigned(v, raw, "x-conn", "other.cmd"); err == nil || q != nil {
		t.Errorf("a record of another command was accepted: %+v", q)
	}
	if q, err := connector.FromSigned(v, raw, "other-conn", "x.cmd"); err == nil || q != nil {
		t.Errorf("a record of another connector was accepted: %+v", q)
	}
}
