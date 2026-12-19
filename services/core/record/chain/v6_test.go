package chain_test

// BEN-39 P1d (A1490, A1507 (OD-P-228), A1512, A1518; REQ-AUD-001, REQ-AUD-006; INV-10, INV-11, INV-12; AGENT-15). The chain writes and verifies record-event.v6 for the
// three Mode 2 event types only, chooses the rules from the version inside the signed bytes (A1089), admits the three new SecurityKinds in v6 only, and reads the
// principal kind of an end user as v6 (and v5) spell it: end_user. Pure: no database. All keys and data are SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

var newV6Types = []string{"PROPOSAL_RECEIVED", "PROPOSAL_DEDUPLICATED", "AGENT_KEY_LIST_STATE_CHANGED"}

func loadV6(t *testing.T) schemaDefs {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/schemas/record-event.v6.json")
	if err != nil {
		t.Fatal(err)
	}
	var s schemaDefs
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// The writer's v6 sets and the v6 contract cannot drift apart (REQ-AUD-001).
func TestWriterSetsEqualTheV6SchemaEnums(t *testing.T) {
	s := loadV6(t)
	if got, want := chain.EventTypesV6(), sortedCopy(s.Defs["RecordEventType"].Enum); !reflect.DeepEqual(got, want) {
		t.Errorf("EventTypesV6 = %v\nwant the schema's %v", got, want)
	}
	if got, want := chain.SecurityKindsV6(), sortedCopy(s.Defs["SecurityKind"].Enum); !reflect.DeepEqual(got, want) {
		t.Errorf("SecurityKindsV6 = %v\nwant the schema's %v", got, want)
	}
	v4 := map[string]bool{}
	for _, e := range chain.EventTypesV4() {
		v4[e] = true
	}
	for _, e := range newV6Types {
		if v4[e] {
			t.Errorf("%s is a v4 type: the Mode 2 types are v6 only", e)
		}
	}
	for _, k := range []string{"DELEGATION_INVALID", "CREDENTIAL_REVOKED", "PROPOSAL_REPLAYED"} {
		for _, old := range chain.SecurityKinds() {
			if old == k {
				t.Errorf("%s is a v3/v4 kind: the Mode 2 kinds are v6 only", k)
			}
		}
	}
}

// v6Row is one signed row of tenant ten_ver: eventType written by writtenBy for actor, with the version in the body and the column.
func v6Row(t *testing.T, eventType, actor, kind, bodyVersion, columnVersion string) chain.Row {
	t.Helper()
	const tenant = "ten_ver"
	ev := chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-edge", Actor: actor, EventType: eventType, Kind: kind, ObjectRef: "prp_ver001"}
	ph, _, err := chain.PayloadHash(nil)
	if err != nil {
		t.Fatal(err)
	}
	body := chain.Body(ev, "recev_ver001", 1, chain.GenesisHash(tenant), ph, versionAt)
	body["schema_version"] = bodyVersion
	h, err := chain.Hash(chain.GenesisHash(tenant), body)
	if err != nil {
		t.Fatal(err)
	}
	bj, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return chain.Row{Seq: 1, EventID: "recev_ver001", PrevHash: chain.GenesisHash(tenant), Hash: h, WrittenBy: "core-edge", Actor: actor, EventType: eventType,
		ObjectRef: "prp_ver001", PayloadHash: ph, CorrelationID: "corr_abc123", SchemaVersion: columnVersion, Body: string(bj)}
}

func TestTheVerifierReadsV6FromTheSignedVersion(t *testing.T) {
	ok := []struct{ name, typ, actor, version string }{
		{"a proposal for an end user", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "6.0"},
		{"a dedup for an operator principal", "PROPOSAL_DEDUPLICATED", "operator:usr_SYN01", "6.0"},
		{"the key list, written by the core as itself", "AGENT_KEY_LIST_STATE_CHANGED", "core-edge", "6.0"},
		{"a carried v5 type at major 6", "GRANT_SPENT", "core-edge", "6.1"},
	}
	for _, c := range ok {
		if n, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, c.typ, c.actor, "", c.version, c.version)}); err != nil || n != 1 {
			t.Errorf("%s: verified %d, err %v; want OK", c.name, n, err)
		}
	}
	bad := []struct{ name, typ, actor, body, column string }{
		{"a Mode 2 type labelled v4", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "4.0", "4.0"},
		{"a Mode 2 type labelled v3", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "3.0", "3.0"},
		{"a Mode 2 type labelled v5", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "5.0", "5.0"},
		{"the v1 to v4 name of an end user in v6", "PROPOSAL_RECEIVED", "customer:usr_SYN01", "6.0", "6.0"},
		{"the v6 name of an end user in v4", "GRANT_SPENT", "end_user:usr_SYN01", "4.0", "4.0"},
		{"an agent is never the actor", "PROPOSAL_RECEIVED", "agent:agt_SYN01", "6.0", "6.0"},
		{"the body says 6.0, the column 4.0", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "6.0", "4.0"},
		{"a malformed v6 minor", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "6.x", "6.x"},
		{"major 7", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "7.0", "7.0"},
	}
	for _, c := range bad {
		_, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, c.typ, c.actor, "", c.body, c.column)})
		if got := breakOf(t, err); got != chain.BreakSchema {
			t.Errorf("%s: break %s, want %s", c.name, got, chain.BreakSchema)
		}
	}
}

// A1089: re-labelling a v6 body as v4 (or the reverse) with the column to match no longer hashes to the stored hash, or is not a version the type has.
func TestReLabellingAV6EventBreaksIt(t *testing.T) {
	r := v6Row(t, "GRANT_SPENT", "core-edge", "", "6.0", "6.0")
	var body map[string]any
	if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
		t.Fatal(err)
	}
	body["schema_version"] = "4.0"
	bj, _ := json.Marshal(body)
	r.Body, r.SchemaVersion = string(bj), "4.0"
	if _, err := chain.VerifyRows("ten_ver", []chain.Row{r}); breakOf(t, err) != chain.BreakHash {
		t.Errorf("6.0 re-labelled 4.0: break %v, want %s", err, chain.BreakHash)
	}
}
