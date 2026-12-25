package modes_test

// TRU-21 (REQ-TRU-017; D-25 in DEC-2026-12-22-founder-decisions-io, Interim; AGENT-16): the capability evidence record and the Founder waiver. No threshold is set in code or here: the values below
// are SYNTHETIC test values, labelled so.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

const (
	capID     = "tst.cap.example_write"
	packVer   = "tst@1.0"
	connID    = "synthetic-conn"
	committed = "0123abc"
)

func ptr[T any](v T) *T { return &v }

// syntheticRecord is a record that meets D-25 under the SYNTHETIC label with test values.
func syntheticRecord() *contracts.CapabilityEvidenceRecordV1 {
	b := contracts.CapabilityEvidenceRecordV1EvidenceToEnterGoverned{IndependentCaseCount: ptr(int64(7)), SelectionMethod: ptr("SYNTHETIC test value"), BoundMethod: ptr("SYNTHETIC test value"), BlockingFailureClasses: []string{"SYNTHETIC_CLASS"}}
	return &contracts.CapabilityEvidenceRecordV1{SchemaVersion: "1.0", Label: contracts.CapabilityEvidenceRecordV1LabelVALIDATED, CapabilityId: capID, PackVersion: ptr(packVer), ConnectorId: ptr(connID),
		ConnectorQualificationTier: ptr(contracts.CapabilityEvidenceRecordV1ConnectorQualificationTierA), EvidenceToEnterGoverned: b, RecordCommittedIn: ptr(committed)}
}

func realBasis() modes.GovernedBasis {
	return modes.GovernedBasis{Evidence: syntheticRecord(), PackVersion: packVer, ConnectorID: connID, Tier: "A", Declaring: 1, HandoffDeclared: true, HandoffDestination: true}
}

func waiverBasis() modes.GovernedBasis {
	r := syntheticRecord()
	r.EvidenceToEnterGoverned = contracts.CapabilityEvidenceRecordV1EvidenceToEnterGoverned{}
	r.FounderWaiver = ptr("DEC-2026-12-22-example-waiver")
	return modes.GovernedBasis{Evidence: r, PackVersion: "tst@2.0", ConnectorID: "other-conn", Tier: "B", Declaring: 1, HandoffDeclared: true, HandoffDestination: true} // a waiver is for the capability: pack and connector may have moved
}

// REQ-TRU-017: a record that is committed, labelled VALIDATED, for this capability, pack, connector and tier, with every D-25 value set, is the evidence. On a real tenant only.
func TestAValidatedCommittedRecordIsTheEvidence(t *testing.T) {
	if err := modes.CheckGoverned(false, capID, realBasis()); err != nil {
		t.Errorf("refused: %v", err)
	}
}

// REQ-TRU-017: every way a record can fall short is a refusal with the one code.
func TestEveryShortfallOfARecordIsRefused(t *testing.T) {
	mut := map[string]func(*modes.GovernedBasis){
		"no record":              func(b *modes.GovernedBasis) { b.Evidence = nil },
		"not committed":          func(b *modes.GovernedBasis) { b.Evidence.RecordCommittedIn = nil },
		"empty commit":           func(b *modes.GovernedBasis) { b.Evidence.RecordCommittedIn = ptr("") },
		"synthetic label":        func(b *modes.GovernedBasis) { b.Evidence.Label = contracts.CapabilityEvidenceRecordV1LabelSYNTHETIC },
		"another capability":     func(b *modes.GovernedBasis) { b.Evidence.CapabilityId = "tst.cap.other_write" },
		"another pack version":   func(b *modes.GovernedBasis) { b.PackVersion = "tst@1.1" },
		"no pack version":        func(b *modes.GovernedBasis) { b.Evidence.PackVersion = nil },
		"another connector":      func(b *modes.GovernedBasis) { b.ConnectorID = "other-conn" },
		"another tier":           func(b *modes.GovernedBasis) { b.Tier = "B" },
		"no tier on the record":  func(b *modes.GovernedBasis) { b.Evidence.ConnectorQualificationTier = nil },
		"no case count":          func(b *modes.GovernedBasis) { b.Evidence.EvidenceToEnterGoverned.IndependentCaseCount = nil },
		"zero case count":        func(b *modes.GovernedBasis) { b.Evidence.EvidenceToEnterGoverned.IndependentCaseCount = ptr(int64(0)) },
		"no selection method":    func(b *modes.GovernedBasis) { b.Evidence.EvidenceToEnterGoverned.SelectionMethod = nil },
		"blank selection method": func(b *modes.GovernedBasis) { b.Evidence.EvidenceToEnterGoverned.SelectionMethod = ptr("  ") },
		"no bound method":        func(b *modes.GovernedBasis) { b.Evidence.EvidenceToEnterGoverned.BoundMethod = nil },
		"no blocking classes":    func(b *modes.GovernedBasis) { b.Evidence.EvidenceToEnterGoverned.BlockingFailureClasses = nil },
		"blank blocking class":   func(b *modes.GovernedBasis) { b.Evidence.EvidenceToEnterGoverned.BlockingFailureClasses = []string{""} },
		"the empty template": func(b *modes.GovernedBasis) {
			b.Evidence.EvidenceToEnterGoverned = contracts.CapabilityEvidenceRecordV1EvidenceToEnterGoverned{}
		},
		"unknown schema version": func(b *modes.GovernedBasis) { b.Evidence.SchemaVersion = "2.0" },
	}
	for name, m := range mut {
		b := realBasis()
		m(&b)
		err := modes.CheckGoverned(false, capID, b)
		if modes.CodeOf(err) != modes.CodeGovernedEvidence {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// REQ-TRU-017: the record counts only for the capability asked. A record is bound to the capability the setting names, whatever the basis claims.
func TestARecordCountsOnlyForItsOwnCapability(t *testing.T) {
	if err := modes.CheckGoverned(false, "tst.cap.other_write", realBasis()); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Errorf("%v", err)
	}
}

// A1792 (d), REQ-TRU-017: a waiver "checked by form only" is not accepted for any non-bench class. Until waivers are verified against a committed Founder decision, a real tenant has NO waiver path: a
// record that carries a waiver is refused, whatever else it holds, and the only way to GOVERNED is the committed D-25 evidence record.
func TestARealTenantHasNoWaiverPathToGoverned(t *testing.T) {
	if err := modes.CheckGoverned(false, capID, waiverBasis()); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Errorf("a waiver was accepted on a real tenant: %v", err)
	}
	for name, m := range map[string]func(*modes.GovernedBasis){
		"a well-formed committed waiver": func(b *modes.GovernedBasis) {},
		"a waiver and complete evidence": func(b *modes.GovernedBasis) {
			*b = realBasis()
			b.Evidence.FounderWaiver = ptr("DEC-2026-12-22-example-waiver")
		},
		"a waiver with free text":          func(b *modes.GovernedBasis) { b.Evidence.FounderWaiver = ptr("the Founder said yes") },
		"an empty waiver":                  func(b *modes.GovernedBasis) { b.Evidence.FounderWaiver = ptr("") },
		"a waiver under another pack only": func(b *modes.GovernedBasis) { b.PackVersion = "tst@9.9" },
		"a waiver and no record at all":    func(b *modes.GovernedBasis) { b.Evidence = nil },
	} {
		b := waiverBasis()
		m(&b)
		if err := modes.CheckGoverned(false, capID, b); modes.CodeOf(err) != modes.CodeGovernedEvidence {
			t.Errorf("%s: %v", name, err)
		}
	}
	// the reason says there is no waiver path, and names no value
	err := modes.CheckGoverned(false, capID, waiverBasis())
	if err == nil || !strings.Contains(err.Error(), "waiver") || strings.Contains(err.Error(), "DEC-2026") {
		t.Errorf("the reason: %v", err)
	}
	// the evidence path still works on a real tenant: the loader's record, null waiver
	if err := modes.CheckGoverned(false, capID, realBasis()); err != nil {
		t.Errorf("the committed evidence record was refused: %v", err)
	}
}

// A synthetic tenant needs neither (SoT §39: "on a real tenant"); a synthetic-labelled record meets D-25 there and only there.
func TestASyntheticTenantNeedsNoEvidence(t *testing.T) {
	if err := modes.CheckGoverned(true, capID, modes.GovernedBasis{}); err != nil {
		t.Errorf("%v", err)
	}
	b := realBasis()
	b.Evidence.Label = contracts.CapabilityEvidenceRecordV1LabelSYNTHETIC
	if err := modes.CheckGoverned(false, capID, b); err == nil {
		t.Error("a SYNTHETIC record satisfied a real tenant")
	}
}

// The empty template of the contract parses and never counts: the Founder's values are not set until the Founder sets them.
func TestTheEmptyTemplateParsesAndNeverCounts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "valid", "capability-evidence-record", "empty_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := modes.ParseEvidenceRecord(raw)
	if err != nil {
		t.Fatalf("the template does not parse: %v", err)
	}
	b := modes.GovernedBasis{Evidence: &rec, PackVersion: packVer, ConnectorID: connID, Tier: "A"}
	if err := modes.CheckGoverned(false, capID, b); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Errorf("the empty template counted: %v", err)
	}
}

// ParseEvidenceRecord is strict: an unknown member, a bad pattern, text after the document, a duplicate member and a null where the contract has none are refused.
func TestParseEvidenceRecordIsStrict(t *testing.T) {
	good := `{"schema_version":"1.0","label":"SYNTHETIC","capability_id":"tst.cap.example_write","pack_version":null,"connector_id":null,"connector_qualification_tier":null,
	"evidence_to_enter_governed":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},
	"evidence_to_raise_autonomy_or_exposure":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},"founder_waiver":null,"record_committed_in":null}`
	if _, err := modes.ParseEvidenceRecord([]byte(good)); err != nil {
		t.Fatalf("%v", err)
	}
	bad := map[string]string{
		"unknown member":  `{"extra":1,` + good[1:],
		"trailing data":   good + `{}`,
		"waiver text":     replace(good, `"founder_waiver":null`, `"founder_waiver":"yes"`),
		"commit text":     replace(good, `"record_committed_in":null`, `"record_committed_in":"yesterday"`),
		"pack pattern":    replace(good, `"pack_version":null`, `"pack_version":"Tst 1"`),
		"tier d":          replace(good, `"connector_qualification_tier":null`, `"connector_qualification_tier":"D"`),
		"empty":           ``,
		"not an object":   `[]`,
		"duplicate label": replace(good, `"label":"SYNTHETIC"`, `"label":"SYNTHETIC","label":"VALIDATED"`),
	}
	for name, raw := range bad {
		if _, err := modes.ParseEvidenceRecord([]byte(raw)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func replace(s, old, new string) string {
	i := indexOf(s, old)
	if i < 0 {
		panic("test fixture: " + old)
	}
	return s[:i] + new + s[i+len(old):]
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
