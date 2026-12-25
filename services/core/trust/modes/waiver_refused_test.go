package modes_test

// TRU-RELEASE-2c, A2134 (REQ-TRU-017; A1895 "no waiver route"; AGENT-15): until the field is removed by a version bump, ANY value in `founder_waiver` is refused, on a real tenant and on a
// synthetic one, at the reader and at the check, with a typed reason that is not a value. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

const waiverNull = `"founder_waiver":null`

const v1Record = `{"schema_version":"1.0","label":"SYNTHETIC","capability_id":"tst.cap.example_write","pack_version":null,"connector_id":null,"connector_qualification_tier":null,
	"evidence_to_enter_governed":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},
	"evidence_to_raise_autonomy_or_exposure":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},"founder_waiver":null,"record_committed_in":null}`

// REQ-TRU-017, A2134: the reader refuses every non-null value of the field with the typed ErrWaiverField, whatever the value is: a well-formed decision id, free text, the empty string, a number, an
// object, a list, a boolean.
func TestTheReaderRefusesAnyValueOfTheWaiverField(t *testing.T) {
	for name, v := range map[string]string{
		"a well-formed decision id": `"DEC-2026-12-22-example-waiver"`,
		"free text":                 `"the Founder said yes"`,
		"the empty string":          `""`,
		"a space":                   `" "`,
		"a number":                  `1`,
		"zero":                      `0`,
		"false":                     `false`,
		"true":                      `true`,
		"an empty object":           `{}`,
		"an empty list":             `[]`,
	} {
		_, err := modes.ParseEvidenceRecord([]byte(strings.Replace(v1Record, waiverNull, `"founder_waiver":`+v, 1)))
		if !errors.Is(err, modes.ErrWaiverField) {
			t.Errorf("%s: want ErrWaiverField, got %v", name, err)
		}
		if err != nil && strings.Contains(err.Error(), "DEC-2026") {
			t.Errorf("%s: the reason names the value: %v", name, err)
		}
	}
	if _, err := modes.ParseEvidenceRecord([]byte(v1Record)); err != nil {
		t.Errorf("a record with a null waiver is read as before: %v", err)
	}
}

// REQ-TRU-017, A2134: the check refuses a record that carries a waiver on a SYNTHETIC tenant too (it used to return before it looked), with the typed reason and no value.
func TestTheCheckRefusesAWaiverOnARealAndOnASyntheticTenant(t *testing.T) {
	for _, synthetic := range []bool{false, true} {
		for name, w := range map[string]string{"a decision id": "DEC-2026-12-22-example-waiver", "free text": "yes", "empty": ""} {
			b := realBasis()
			b.Evidence.FounderWaiver = ptr(w)
			err := modes.CheckGoverned(synthetic, capID, b)
			if !errors.Is(err, modes.ErrWaiverField) || !errors.Is(err, modes.ErrRefused) || modes.CodeOf(err) != modes.CodeGovernedEvidence {
				t.Errorf("synthetic=%v %s: %v", synthetic, name, err)
			}
			if err != nil && strings.Contains(err.Error(), "DEC-2026") {
				t.Errorf("the reason names the value: %v", err)
			}
		}
	}
	// no record, no waiver: a synthetic tenant still needs nothing.
	if err := modes.CheckGoverned(true, capID, modes.GovernedBasis{}); err != nil {
		t.Errorf("%v", err)
	}
}
