package chain_test

// TRU-14, A2411, R17 of 2 Jan 2027 (REQ-AUD-001, REQ-AUD-006; INV-10, INV-11; AGENT-15). The chain writes and verifies record-event.v7, the v6 set with the core reason codes read from
// enums.v7, chooses the rules from the version inside the signed bytes (A1089), and signs it under its own label. Pure: no database. All data is SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestWriterSetEqualsTheV7SchemaEnum(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/schemas/record-event.v7.json")
	if err != nil {
		t.Fatal(err)
	}
	var s schemaDefs
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if got, want := chain.EventTypesV6(), sortedCopy(s.Defs["RecordEventType"].Enum); !reflect.DeepEqual(got, want) {
		t.Errorf("the v6 set = %v\nwant the v7 schema's %v", got, want)
	}
}

func TestTheVerifierReadsV7FromTheSignedVersion(t *testing.T) {
	for _, typ := range []string{"TRUST_REFUSED", "PROPOSAL_RECEIVED"} {
		if n, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, typ, "core-edge", "", "7.0", "7.0")}); err != nil || n != 1 {
			t.Errorf("%s at 7.0: verified %d, err %v; want OK", typ, n, err)
		}
	}
	if _, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, "TRUST_REFUSED", "core-edge", "", "7.0", "4.14")}); breakOf(t, err) != chain.BreakSchema {
		t.Errorf("the body says 7.0 and the column 4.14: want %s", chain.BreakSchema)
	}
	if _, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, "ACTION_HELD", "core-edge", "", "7.0", "7.0")}); breakOf(t, err) != chain.BreakSchema {
		t.Errorf("a hold type at major 7: want %s (the hold types are v8 only)", chain.BreakSchema)
	}
	for _, v := range []string{"7.x", "70.0", "9.0"} {
		if _, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, "TRUST_REFUSED", "core-edge", "", v, v)}); breakOf(t, err) != chain.BreakSchema {
			t.Errorf("version %s: want %s", v, chain.BreakSchema)
		}
	}
}
