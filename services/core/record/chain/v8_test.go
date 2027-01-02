package chain_test

// ING-22 (the Architect's ruling of 1 Jan 2027, item 1(a); REQ-AUD-001, REQ-AUD-006; INV-10, INV-11, INV-30; AGENT-15). The chain writes and verifies record-event.v8 for
// the four hold event types only, chooses the rules from the version inside the signed bytes (A1089), and still refuses major 7, which no writer admits. Pure: no database.
// All data is SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

var newV8Types = []string{"ACTION_HELD", "HOLD_RELEASED", "HOLD_REFUSED", "HOLD_EXPIRED"}

// The writer's v8 set and the v8 contract cannot drift apart (REQ-AUD-001).
func TestWriterSetEqualsTheV8SchemaEnum(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/schemas/record-event.v8.json")
	if err != nil {
		t.Fatal(err)
	}
	var s schemaDefs
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if got, want := chain.EventTypesV8(), sortedCopy(s.Defs["RecordEventType"].Enum); !reflect.DeepEqual(got, want) {
		t.Errorf("EventTypesV8 = %v\nwant the schema's %v", got, want)
	}
	v6 := map[string]bool{}
	for _, e := range chain.EventTypesV6() {
		v6[e] = true
	}
	for _, e := range newV8Types {
		if v6[e] {
			t.Errorf("%s is a v6 type: the hold types are v8 only", e)
		}
	}
}

func TestTheVerifierReadsV8FromTheSignedVersion(t *testing.T) {
	for _, typ := range newV8Types {
		if n, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, typ, "core-edge", "", "8.0", "8.0")}); err != nil || n != 1 {
			t.Errorf("%s at 8.0: verified %d, err %v; want OK", typ, n, err)
		}
		for _, v := range []string{"6.0", "4.0", "3.0", "7.0", "8.x"} {
			_, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, typ, "core-edge", "", v, v)})
			if got := breakOf(t, err); got != chain.BreakSchema {
				t.Errorf("%s at %s: break %s, want %s", typ, v, got, chain.BreakSchema)
			}
		}
	}
	if _, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, "ACTION_HELD", "core-edge", "", "8.0", "6.0")}); breakOf(t, err) != chain.BreakSchema {
		t.Errorf("the body says 8.0 and the column 6.0: want %s", chain.BreakSchema)
	}
	if n, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "", "8.0", "8.0")}); err != nil || n != 1 {
		t.Errorf("a carried v6 type at major 8: verified %d, err %v; want OK (v8 carries v6)", n, err)
	}
}
