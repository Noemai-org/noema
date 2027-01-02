package chain_test

// BEN-39 P1d (A1490, A1507 (OD-P-228), A1512, A1518; REQ-AUD-001, REQ-AUD-006; INV-10, INV-11, INV-12; AGENT-15). The chain writes and verifies record-event.v6 for the
// three Mode 2 event types only, chooses the rules from the version inside the signed bytes (A1089), admits the three new SecurityKinds in v6 only, and reads the
// principal kind of an end user as v6 (and v5) spell it: end_user. Pure: no database. All keys and data are SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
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
		{"a Mode 2 type labelled v4", "AGENT_KEY_LIST_STATE_CHANGED", "core-edge", "4.0", "4.0"},
		{"a Mode 2 type labelled v3", "AGENT_KEY_LIST_STATE_CHANGED", "core-edge", "3.0", "3.0"},
		{"a Mode 2 type labelled v5", "AGENT_KEY_LIST_STATE_CHANGED", "core-edge", "5.0", "5.0"},
		{"the v1 to v4 name of an end user in v6", "PROPOSAL_RECEIVED", chain.StoredKind(chain.KindEndUser) + ":usr_SYN01", "6.0", "6.0"},
		{"the v6 name of an end user in v4", "GRANT_SPENT", "end_user:usr_SYN01", "4.0", "4.0"},
		{"an agent is never the actor", "PROPOSAL_RECEIVED", "agent:agt_SYN01", "6.0", "6.0"},
		{"the body says 6.0, the column 4.0", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "6.0", "4.0"},
		{"a malformed v6 minor", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "6.x", "6.x"},
		{"major 9 (major 7 is admitted since R17, TRU-14: v7_test.go)", "PROPOSAL_RECEIVED", "end_user:usr_SYN01", "9.0", "9.0"},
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

// kindRow is v6Row for a SECURITY_EVENT-shaped row whose signed body carries kind as given (nil: no kind member), at version, hashed again so only the kind rule can break it.
func kindRow(t *testing.T, eventType string, kind any, version string) chain.Row {
	t.Helper()
	r := v6Row(t, eventType, "core-edge", "", version, version)
	var body map[string]any
	dec := json.NewDecoder(strings.NewReader(r.Body))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		t.Fatal(err)
	}
	if kind != nil {
		body["kind"] = kind
	}
	h, err := chain.Hash(r.PrevHash, body)
	if err != nil {
		t.Fatal(err)
	}
	bj, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r.Body, r.Hash = string(bj), h
	return r
}

// A1680 (SR finding 1; REQ-AUD-001, INV-10, PERD 32.2): the verifier, not only the writer, checks the SecurityKind of a stored event against the SecurityKinds of the
// version inside the signed bytes (A1089). A Mode 2 kind is a v6 kind only, a kind is carried by SECURITY_EVENT and only there, and an unknown kind is a break.
func TestTheVerifierChecksTheSecurityKindOfTheSignedVersion(t *testing.T) {
	ok := []struct {
		name, version string
		kind          any
	}{
		{"a Mode 2 kind in v6", "6.0", "DELEGATION_INVALID"},
		{"a Mode 2 kind in a later v6 minor", "6.1", "PROPOSAL_REPLAYED"},
		{"a v3 kind in v6", "6.0", "SIGNATURE_INVALID"},
		{"a v3 kind in v3", "3.0", "SIGNATURE_INVALID"},
		{"a v3 kind in v4", "4.0", "SIGNATURE_INVALID"},
	}
	for _, c := range ok {
		if n, err := chain.VerifyRows("ten_ver", []chain.Row{kindRow(t, "SECURITY_EVENT", c.kind, c.version)}); err != nil || n != 1 {
			t.Errorf("%s: verified %d, err %v; want OK", c.name, n, err)
		}
	}
	bad := []struct {
		name, typ, version string
		kind               any
	}{
		{"a Mode 2 kind in v3", "SECURITY_EVENT", "3.0", "DELEGATION_INVALID"},
		{"a Mode 2 kind in v4", "SECURITY_EVENT", "4.0", "CREDENTIAL_REVOKED"},
		{"a Mode 2 kind in a v4 minor", "SECURITY_EVENT", "4.5", "PROPOSAL_REPLAYED"},
		{"an unknown kind in v6", "SECURITY_EVENT", "6.0", "AGENT_SAID_SO"},
		{"an unknown kind in v3", "SECURITY_EVENT", "3.0", "AGENT_SAID_SO"},
		{"a lower-case kind", "SECURITY_EVENT", "6.0", "delegation_invalid"},
		{"a kind that is not a string", "SECURITY_EVENT", "6.0", 7},
		{"an empty kind", "SECURITY_EVENT", "6.0", ""},
		{"a SECURITY_EVENT with no kind", "SECURITY_EVENT", "6.0", nil},
		{"a SECURITY_EVENT with no kind in v3", "SECURITY_EVENT", "3.0", nil},
		{"a kind on another type", "GRANT_SPENT", "6.0", "SIGNATURE_INVALID"},
		{"a kind on a Mode 2 type", "PROPOSAL_RECEIVED", "6.0", "PROPOSAL_REPLAYED"},
	}
	for _, c := range bad {
		_, err := chain.VerifyRows("ten_ver", []chain.Row{kindRow(t, c.typ, c.kind, c.version)})
		if got := breakOf(t, err); got != chain.BreakSchema {
			t.Errorf("%s: break %s (%v), want %s", c.name, got, err, chain.BreakSchema)
		}
	}
}

// A1680 (SR finding 2), A1136: the contract table lists every record-event.v6 type, and a Mode 2 type at exactly the version the writer gives it when the caller names
// none (SchemaVersionV6), so a writer of a Mode 2 type is held to the table by writer_versions_test.go with no exception of its own.
func TestTheTableListsTheModeTwoTypesAtTheWritersVersion(t *testing.T) {
	for _, typ := range newV6Types {
		got, ok := contracts.EventSchemaVersions(typ)
		if !ok || !reflect.DeepEqual(got, []string{chain.SchemaVersionV6}) {
			t.Errorf("the table gives %s %v (listed %v), want [%s]", typ, got, ok, chain.SchemaVersionV6)
		}
	}
	for _, typ := range chain.EventTypesV6() {
		if _, ok := contracts.EventMinor(typ); !ok {
			t.Errorf("record-event.v6 type %s has no entry in contracts/record-event-versions.json", typ)
		}
	}
}

// A1680, REQ-AUD-001 (INV-10): the kind rule reads the signed body, so editing the event_type column of a signed SECURITY_EVENT is a COLUMNS break at that event, as
// for every other event (property_test.go, TestAnySingleTamperingIsDetectedAtTheEventItTouches; found by its rapid draw in CI on P4's head ad892d1b3), not a SCHEMA
// break caused by the kind the honest body carries. The edited column is one the signed version lists, so only the column binding can catch it.
func TestEditingTheTypeColumnOfASecurityEventIsAColumnsBreak(t *testing.T) {
	for _, edited := range []string{"VERDICT", "GRANT_SPENT", "PROPOSAL_RECEIVED"} {
		r := kindRow(t, "SECURITY_EVENT", "INJECTION_DETECTED", "6.0")
		r.EventType = edited
		_, err := chain.VerifyRows("ten_ver", []chain.Row{r})
		if got := breakOf(t, err); got != chain.BreakColumns {
			t.Errorf("event_type column edited to %s: break %s (%v), want %s", edited, got, err, chain.BreakColumns)
		}
	}
	// The other way: a GRANT_SPENT row (no kind) whose column is edited to SECURITY_EVENT is a COLUMNS break too, not a missing-kind SCHEMA break.
	r := kindRow(t, "GRANT_SPENT", nil, "6.0")
	r.EventType = "SECURITY_EVENT"
	_, err := chain.VerifyRows("ten_ver", []chain.Row{r})
	if got := breakOf(t, err); got != chain.BreakColumns {
		t.Errorf("event_type column edited to SECURITY_EVENT: break %s (%v), want %s", got, err, chain.BreakColumns)
	}
}
