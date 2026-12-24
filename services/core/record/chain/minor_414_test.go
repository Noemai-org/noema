package chain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// record-event.v4 minor 4.14 (A1960, CAP-01; REQ-CAP-003, REQ-OPS-002, REQ-AUD-001; AGENT-15): the SecurityKind TRIPWIRE_RULES_REFUSED and the grant-void reason CIRCUIT_OPEN are of record-event.v4 and v6,
// and an event of "3.0" carries neither, so the older schema never has to verify a value it does not list. SYNTHETIC data only.

func TestTheKindAndReasonSetsOfVersion4AreTheSchemas(t *testing.T) {
	for _, file := range []string{"record-event.v4.json", "record-event.v5.json", "record-event.v6.json"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", file))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Defs map[string]struct {
				Enum []string `json:"enum"`
			} `json:"$defs"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		kinds, reasons := doc.Defs["SecurityKind"].Enum, doc.Defs["GrantVoidReason"].Enum
		sort.Strings(kinds)
		sort.Strings(reasons)
		wantKinds := SecurityKindsV4()
		if file == "record-event.v6.json" {
			wantKinds = SecurityKindsV6()
		}
		if !reflect.DeepEqual(kinds, wantKinds) || !reflect.DeepEqual(reasons, GrantVoidReasonsV4()) {
			t.Errorf("%s lists the kinds %v and the reasons %v; the chain has %v and %v", file, kinds, reasons, wantKinds, GrantVoidReasonsV4())
		}
	}
}

func TestTheNewKindAndReasonNeedVersion4(t *testing.T) {
	kind := Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "core-execution", Actor: "core-execution", EventType: "SECURITY_EVENT", ObjectRef: "pck_synth01", Kind: "TRIPWIRE_RULES_REFUSED"}
	void := Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "core-execution", Actor: "core-execution", EventType: "GRANT_VOIDED", ObjectRef: "grt_synth01", Reason: "CIRCUIT_OPEN"}
	for _, ev := range []Event{kind, void} {
		if err := validate(ev); err != nil {
			t.Errorf("%s: %v", ev.EventType, err)
		}
		for version, ok := range map[string]bool{"": false, "3.0": false, "4.14": true, "6.0": true, "5.0": false} {
			ev.SchemaVersion = version
			if err := checkVersion(ev); (err == nil) != ok {
				t.Errorf("%s at %q: %v, want admitted %v", ev.EventType, version, err, ok)
			}
		}
	}
	old := void
	old.Reason, old.SchemaVersion = "WRITES_DISABLED", "3.0" // an event of before stays as it was
	if err := checkVersion(old); err != nil {
		t.Error(err)
	}
}
