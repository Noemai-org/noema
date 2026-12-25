package modes_test

// TRU-RELEASE-2c, A2134 step 2 (REQ-TRU-017; AGENT-15): the evidence reader reads capability-evidence-record.v2, which has no `founder_waiver`; a version 1 record is still read, a null waiver
// included, and a waiver value in either version is refused with the typed ErrWaiverField. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

const v2Record = `{"schema_version":"2.0","label":"VALIDATED","capability_id":"tst.cap.example_write","pack_version":"tst@1.0","connector_id":"synthetic-conn","connector_qualification_tier":"A",
	"evidence_to_enter_governed":{"independent_case_count":7,"selection_method":"SYNTHETIC test value","bound_method":"SYNTHETIC test value","blocking_failure_classes":["SYNTHETIC_CLASS"]},
	"evidence_to_raise_autonomy_or_exposure":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},"record_committed_in":"0123abc"}`

// A2134: a version 2 record is read, and it meets D-25 as the version 1 record did.
func TestAVersionTwoRecordIsReadAndCounts(t *testing.T) {
	rec, err := modes.ParseEvidenceRecord([]byte(v2Record))
	if err != nil {
		t.Fatalf("%v", err)
	}
	if rec.SchemaVersion != contracts.CapabilityEvidenceRecordV2SchemaVersion20 {
		t.Errorf("schema_version %q", rec.SchemaVersion)
	}
	if err := modes.CheckGoverned(false, capID, modes.GovernedBasis{Evidence: &rec, PackVersion: packVer, ConnectorID: connID, Tier: "A"}); err != nil {
		t.Errorf("a version 2 record was refused: %v", err)
	}
}

// A2134: the member has no place in version 2: with any value it is the typed refusal, with null it is an unknown member.
func TestAVersionTwoRecordWithTheMemberIsRefused(t *testing.T) {
	for name, v := range map[string]string{"a decision id": `"DEC-2026-12-22-example-waiver"`, "free text": `"yes"`, "empty": `""`, "a number": `1`} {
		_, err := modes.ParseEvidenceRecord([]byte(strings.Replace(v2Record, `"record_committed_in"`, `"founder_waiver":`+v+`,"record_committed_in"`, 1)))
		if !errors.Is(err, modes.ErrWaiverField) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := modes.ParseEvidenceRecord([]byte(strings.Replace(v2Record, `"record_committed_in"`, `"founder_waiver":null,"record_committed_in"`, 1))); err == nil {
		t.Error("a version 2 record with a null founder_waiver member was read")
	}
}

// A2134: a version 1 record with a null waiver is still read, and counts as a version 2 value; one with a waiver is refused (the old records "still read as refused").
func TestAVersionOneRecordIsReadAsBeforeAndNeverWithAWaiver(t *testing.T) {
	v1 := strings.Replace(strings.Replace(v2Record, `"schema_version":"2.0"`, `"schema_version":"1.0"`, 1), `"record_committed_in"`, `"founder_waiver":null,"record_committed_in"`, 1)
	rec, err := modes.ParseEvidenceRecord([]byte(v1))
	if err != nil {
		t.Fatalf("%v", err)
	}
	if rec.SchemaVersion != contracts.CapabilityEvidenceRecordV2SchemaVersion20 {
		t.Errorf("a version 1 record is not carried as version 2: %q", rec.SchemaVersion)
	}
	if err := modes.CheckGoverned(false, capID, modes.GovernedBasis{Evidence: &rec, PackVersion: packVer, ConnectorID: connID, Tier: "A"}); err != nil {
		t.Errorf("%v", err)
	}
	w := strings.Replace(v1, `"founder_waiver":null`, `"founder_waiver":"DEC-2026-12-22-example-waiver"`, 1)
	if _, err := modes.ParseEvidenceRecord([]byte(w)); !errors.Is(err, modes.ErrWaiverField) {
		t.Errorf("a version 1 record with a waiver: %v", err)
	}
	if _, err := modes.ParseEvidenceRecord([]byte(strings.Replace(v2Record, `"2.0"`, `"3.0"`, 1))); err == nil {
		t.Error("a version this core does not read was read")
	}
}
