package recorder_test

// TRU-14 (A205 Q4, A1136; REQ-TRU-001, REQ-AUD-001; AGENT-15): the event Trust writes for a refusal is the one record-event.v4 minor 4.15 defines (4.11, with the reason list of enums.v5: A2285). The patterns and limits are read from the
// contract, never repeated here. Real PostgreSQL. All data is SYNTHETIC.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// refusalFaults lists what TrustRefusedPayload refuses in a stored payload.
func refusalFaults(t *testing.T, raw string) []string {
	t.Helper()
	def, decisionID := schemaDef(t, "record-event.v4.json", "TrustRefusedPayload"), schemaDef(t, "common.v1.json", "DecisionId")
	core := schemaDef(t, "enums.v5.json", "CoreReasonCode")
	reasons := def.Properties["reason_codes"]
	if reasons.MinItems != 1 || !reasons.UniqueItems || len(reasons.Items.OneOf) != 2 || len(core.Enum) == 0 || len(def.Properties) != 2 {
		t.Fatal("the definition is not the one this test reads")
	}
	var p contracts.RecordEventV4TrustRefusedPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil { // closed object, required members, no null
		return []string{err.Error()}
	}
	var out []string
	if !matches(t, decisionID.Pattern, string(p.DecisionId)) {
		out = append(out, "decision_id")
	}
	if len(p.ReasonCodes) == 0 || repeats(p.ReasonCodes) || slices.ContainsFunc(p.ReasonCodes, func(c contracts.RecordEventV4TrustRefusedPayloadReasonCodesItem) bool {
		return !slices.Contains(core.Enum, string(c)) && !matches(t, reasons.Items.OneOf[1].Pattern, string(c))
	}) {
		out = append(out, "reason_codes")
	}
	return out
}

func TestEveryTrustRefusedIsTheEventTheContractDefines(t *testing.T) { // A1136
	if minor, ok := contracts.EventMinor("TRUST_REFUSED"); !ok || minor != "4.15" {
		t.Fatalf("the contract table gives %q, %v; want 4.15", minor, ok)
	}
	for name, r := range map[string]recorder.Request{
		"an early refusal": gateRequest(t, decide.T4Capability, turnA, principalA),
		"a core reason":    policyRefusal(t, reasonCode(t, "NO_PERMITTING_RULE")),
		"a pack reason":    policyRefusal(t, reasonCode(t, "test.reason.admission_hold")),
		"no mode set":      policyRefusal(t, reasonCode(t, "CAPABILITY_MODE_NOT_SET")), // A2285
		"both":             policyRefusal(t, reasonCode(t, "NOT_AUTHORIZED"), reasonCode(t, "test.reason.admission_hold")),
	} {
		w := newWorld(t)
		if _, err := w.write(t, r, true); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rows := w.eventsOf(t, "TRUST_REFUSED")
		if len(rows) != 1 {
			t.Fatalf("%s: %d TRUST_REFUSED events, want one", name, len(rows))
		}
		var body struct {
			SchemaVersion string `json:"schema_version"`
		}
		if err := json.Unmarshal([]byte(rows[0].Body), &body); err != nil || body.SchemaVersion != "4.15" || rows[0].SchemaVersion != "4.15" {
			t.Errorf("%s: schema_version %q in the column, %q in the signed body (%v); want 4.15", name, rows[0].SchemaVersion, body.SchemaVersion, err)
		}
		if faults := refusalFaults(t, *rows[0].Payload); len(faults) != 0 {
			t.Errorf("%s: payload %s is not of the contract: %v", name, *rows[0].Payload, faults)
		}
	}
}

func TestTheContractCheckOfTrustRefusedRefusesWhatTheContractRefuses(t *testing.T) { // the check above can fail
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "invalid", "record-event.v4", "TrustRefusedPayload__*.json"))
	if err != nil || len(files) < 7 {
		t.Fatalf("%d invalid fixtures (%v), want at least 7", len(files), err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if len(refusalFaults(t, string(raw))) == 0 {
			t.Errorf("%s passes the check", filepath.Base(f))
		}
	}
}
