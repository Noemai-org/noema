package connector_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// SEC-21 (A2010; REQ-EXE-010, REQ-SEC-005; INV-34; SYNTHETIC keys and records): the signed body is rebuilt from the typed record, so a member the stored JSON holds that the record type does not know
// is outside the signature (EL P2 on noema#1853). FromSigned refuses such a stored record before it verifies anything: it is no qualification.
func TestAStoredRecordWithAMemberOutsideTheSignedBodyIsNoQualification(t *testing.T) {
	s, v := signerAndVerifier(t)
	raw, err := s.Seal(context.Background(), qualTenant, signedRec(contracts.ConnectorQualificationRecordV1TierA))
	if err != nil {
		t.Fatal(err)
	}
	if q, err := connector.FromSigned(v, qualTenant, raw, "x-conn", "x.cmd"); err != nil || q == nil {
		t.Fatalf("the untouched record must qualify: %+v %v", q, err)
	}
	s0 := string(raw)
	for name, edited := range map[string]string{
		"a member at the top level":            strings.Replace(s0, `{`, `{"unsigned_note":"x",`, 1),
		"a member inside absence_conditions":   strings.Replace(s0, `"absence_conditions":{`, `"absence_conditions":{"unsigned_note":1,`, 1),
		"a member inside the signature object": strings.Replace(s0, `"sig":{`, `"sig":{"unsigned_note":"x",`, 1),
	} {
		if edited == s0 {
			t.Fatalf("%s: the test did not change the record", name)
		}
		if q, err := connector.FromSigned(v, qualTenant, []byte(edited), "x-conn", "x.cmd"); err == nil || q != nil {
			t.Errorf("%s: a record with a member outside the signed body became a qualification: %+v", name, q)
		}
	}
}
