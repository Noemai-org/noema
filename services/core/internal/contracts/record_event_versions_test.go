package contracts_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// REC-18, A1136 (D8; OD-P-187; AGENT-15): the generated lookup from a Record event type to the version that defines its payload, read from contracts/record-event-versions.json.
// The generator writes it (tools/codegen); this test holds that it is the file, that it covers exactly the types of record-event.v4 and the three types only record-event.v6 has (A1680), and that the lookups answer as the rules in
// tools/contracts/test_rec18_record_event_versions.py say.

var contractsDir = filepath.Join("..", "..", "..", "..", "contracts")

func recordEventTypes(t *testing.T, schema string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractsDir, "schemas", schema))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs struct {
			Type struct {
				Enum []string `json:"enum"`
			} `json:"RecordEventType"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Defs.Type.Enum
}

// A1136: every record-event type, and no other; A1680 (BEN-39 P1d): with the three types only record-event.v6 has, each at 6.0.
func TestEventMinorCoversExactlyTheTypesOfRecordEventV4AndTheTypesOnlyV6Has(t *testing.T) {
	want := recordEventTypes(t, "record-event.v4.json")
	v4 := map[string]bool{}
	for _, e := range want {
		v4[e] = true
	}
	var v6Only []string
	for _, e := range recordEventTypes(t, "record-event.v6.json") {
		if !v4[e] {
			v6Only = append(v6Only, e)
			if got, ok := contracts.EventMinor(e); !ok || got != "6.0" {
				t.Errorf("EventMinor(%q) = %q, %v; a type only record-event.v6 has is written at 6.0", e, got, ok)
			}
		}
	}
	if len(v6Only) != 3 {
		t.Fatalf("record-event.v6 has %d types v4 does not have (%v), want the three Mode 2 types", len(v6Only), v6Only)
	}
	want = append(want, v6Only...)
	got := contracts.EventTypes()
	sort.Strings(want)
	sort.Strings(got)
	if len(got) != len(want) {
		t.Fatalf("the table has %d event types, record-event.v4 and the types only v6 has are %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("table type %q, record-event.v4 or v6 type %q", got[i], want[i])
		}
	}
}

func TestEventMinorIsTheFileAndNotACopy(t *testing.T) { // the generated lookup is the contract file, entry for entry
	raw, err := os.ReadFile(filepath.Join(contractsDir, "record-event-versions.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Versions map[string]struct {
			SchemaVersion string   `json:"schema_version"`
			Also          []string `json:"also_written_as"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for eventType, entry := range file.Versions {
		minor, ok := contracts.EventMinor(eventType)
		if !ok || minor != entry.SchemaVersion {
			t.Errorf("EventMinor(%q) = %q, %v; the file says %q", eventType, minor, ok, entry.SchemaVersion)
		}
		versions, ok := contracts.EventSchemaVersions(eventType)
		want := append([]string{entry.SchemaVersion}, entry.Also...)
		if !ok || len(versions) != len(want) {
			t.Fatalf("EventSchemaVersions(%q) = %v, %v; the file says %v", eventType, versions, ok, want)
		}
		for i := range want {
			if versions[i] != want[i] {
				t.Errorf("EventSchemaVersions(%q) = %v; the file says %v", eventType, versions, want)
			}
		}
	}
}

func TestEventMinorAnswersTheRulesOfTheTable(t *testing.T) { // A1136, A1139, A1089: the defining minor, the unchanged "3.0" of a v3 type, "4.0" of a v4-only type
	for eventType, want := range map[string]string{
		"EFFECT_SLOT_RESERVED":     "4.1",
		"EFFECT_SLOT_DISPATCHED":   "4.6",
		"VERIFICATION_READ":        "4.5",
		"CONNECTOR_QUALIFIED":      "4.3",
		"WORK_ORDER_ISSUED":        "4.3",
		"EFFECT_SLOT_APPLIED":      "4.4",
		"EXPOSURE_RECORDED":        "4.4",
		"POST_REMEDY_WATCH_CLOSED": "4.4",
		"INCIDENT_OPENED":          "4.4",
		"REVALIDATION_FAILED":      "4.5",
		"GRANT_VOIDED":             "4.14",
		"PLAN_CREATED":             "4.14",
		"CONFIRMATION_RECEIVED":    "4.14",
		"EXPLANATION_RENDERED":     "4.14",
		"CIRCUIT_STATE_CHANGED":    "4.8",
		"TRIPWIRE_FIRED":           "4.9",
		"POLICY_EVALUATED":         "4.14",
		"TRUST_REFUSED":            "4.11",
		"SLA_EVALUATED":            "4.12",
		"HANDOFF_OPENED":           "4.13",
		"APPROVAL_GRANTED":         "4.0",
		"GRANT_ISSUED":             "3.0",
		"DISPATCH_ATTEMPTED":       "3.0",
	} {
		if got, ok := contracts.EventMinor(eventType); !ok || got != want {
			t.Errorf("EventMinor(%q) = %q, %v; want %q", eventType, got, ok, want)
		}
	}
	if got, ok := contracts.EventSchemaVersions("VERIFICATION_READ"); !ok || len(got) != 2 || got[0] != "4.5" || got[1] != "3.0" {
		t.Errorf("EventSchemaVersions(VERIFICATION_READ) = %v, %v; want [4.5 3.0]", got, ok)
	}
	if got, ok := contracts.EventSchemaVersions("POLICY_EVALUATED"); !ok || len(got) != 2 || got[0] != "4.14" || got[1] != "4.10" { // TRU-08: an event of 4.10 stays readable
		t.Errorf("EventSchemaVersions(POLICY_EVALUATED) = %v, %v; want [4.14 4.10]", got, ok)
	}
}

func TestEventMinorRefusesATypeTheTableDoesNotList(t *testing.T) { // fail closed: an unknown type has no version
	for _, eventType := range []string{"", "NOT_AN_EVENT", "grant_issued", "GRANT_ISSUED "} {
		if got, ok := contracts.EventMinor(eventType); ok || got != "" {
			t.Errorf("EventMinor(%q) = %q, %v; want no entry", eventType, got, ok)
		}
		if got, ok := contracts.EventSchemaVersions(eventType); ok || got != nil {
			t.Errorf("EventSchemaVersions(%q) = %v, %v; want no entry", eventType, got, ok)
		}
	}
}

func TestEventSchemaVersionsReturnsACopy(t *testing.T) { // a caller cannot change the table
	got, _ := contracts.EventSchemaVersions("VERIFICATION_READ")
	got[0] = "9.9"
	if again, _ := contracts.EventSchemaVersions("VERIFICATION_READ"); again[0] != "4.5" {
		t.Fatalf("the table was changed through a returned slice: %v", again)
	}
}
