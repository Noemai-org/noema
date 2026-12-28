package chain_test

// REC-16 (A1090, A1089; REQ-AUD-001, REQ-AUD-006; INV-10, INV-11). The chain writer and the chain verifier accept record-event.v4, every minor, beside v3, and
// choose the rules of an event from the schema_version inside the signed bytes, never from the column alone. v3 history is unchanged: an event of a v3 type is
// still written as "3.0". All keys and data are SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

var versionAt = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// Writer sets and the v4 contract cannot drift apart (REQ-AUD-001).
func TestWriterSetsEqualTheV4SchemaEnums(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/schemas/record-event.v4.json")
	if err != nil {
		t.Fatal(err)
	}
	var s schemaDefs
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if got, want := chain.EventTypesV4(), sortedCopy(s.Defs["RecordEventType"].Enum); !reflect.DeepEqual(got, want) {
		t.Fatalf("v4 event types: writer %v, schema %v", got, want)
	}
	if len(chain.EventTypesV4()) != 78 { // 73 to 74: TRIPWIRE_FIRED at minor 4.9 (A1768); 74 to 75: TRUST_REFUSED at minor 4.11 (A205); 75 to 76: HANDOFF_OPENED at minor 4.13 (A1891); 76 to 77: POLICY_NO_RULE_MATCHED at minor 4.14 (A2303); 77 to 78: SIGNING_OUTAGE_RECOVERED at minor 4.17 (A2133)
		t.Fatalf("the v4 set has %d types, the contract lists 77", len(chain.EventTypesV4()))
	}
}

// rowOf builds one correctly hashed, unsigned row at seq 1, with the version in the body and the column given.
func rowOf(t *testing.T, eventType, bodyVersion, columnVersion string) chain.Row {
	t.Helper()
	const tenant = "ten_ver"
	ev := chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution", EventType: eventType, ObjectRef: "grt_ver001"}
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
	return chain.Row{Seq: 1, EventID: "recev_ver001", PrevHash: chain.GenesisHash(tenant), Hash: h, WrittenBy: "core-execution", Actor: "core-execution", EventType: eventType,
		ObjectRef: "grt_ver001", PayloadHash: ph, CorrelationID: "corr_abc123", SchemaVersion: columnVersion, Body: string(bj)}
}

func breakOf(t *testing.T, err error) chain.BreakKind {
	t.Helper()
	var be *chain.BreakError
	if !errors.As(err, &be) {
		t.Fatalf("err = %v, want a *chain.BreakError", err)
	}
	return be.Kind
}

// A1090: the verifier takes the version from the signed body. A v3 event of a v3 type and a v4 event of any v4 type, any minor, verify; everything else is a
// schema break, so a version is never accepted on the strength of the column alone (SR's condition on A1089).
func TestTheVerifierChoosesTheRulesFromTheSignedSchemaVersion(t *testing.T) {
	ok := []struct{ typ, version string }{
		{"GRANT_SPENT", "3.0"}, {"GRANT_SPENT", "4.0"}, {"VERIFICATION_READ", "4.2"}, {"EFFECT_SLOT_RESERVED", "4.0"}, {"EFFECT_SLOT_RESERVED", "4.1"},
		{"EXPOSURE_RELEASED", "4.0"}, {"WORK_ORDER_ISSUED", "4.3"}, {"INCIDENT_OPENED", "4.17"},
	}
	for _, c := range ok {
		if n, err := chain.VerifyRows("ten_ver", []chain.Row{rowOf(t, c.typ, c.version, c.version)}); err != nil || n != 1 {
			t.Errorf("%s as %s: verified %d, err %v; want OK", c.typ, c.version, n, err)
		}
	}
	bad := []struct{ name, typ, body, column string }{
		{"a v4-only type labelled v3", "EFFECT_SLOT_RESERVED", "3.0", "3.0"},
		{"a v4-only type labelled 3.7", "EXPOSURE_RELEASED", "3.7", "3.7"},
		{"the body says 4.0, the column 3.0", "GRANT_SPENT", "4.0", "3.0"},
		{"the body says 3.0, the column 4.0", "GRANT_SPENT", "3.0", "4.0"},
		{"the body says 4.0, the column 4.1", "GRANT_SPENT", "4.0", "4.1"},
		{"v5 is not written by this chain yet", "GRANT_SPENT", "5.0", "5.0"},
		{"v2", "GRANT_SPENT", "2.0", "2.0"},
		{"a malformed minor", "GRANT_SPENT", "4.x", "4.x"},
		{"a major with no minor", "GRANT_SPENT", "4", "4"},
		{"an unknown type in v4", "NOT_A_TYPE", "4.0", "4.0"},
	}
	for _, c := range bad {
		_, err := chain.VerifyRows("ten_ver", []chain.Row{rowOf(t, c.typ, c.body, c.column)})
		if got := breakOf(t, err); got != chain.BreakSchema {
			t.Errorf("%s: break %s, want %s", c.name, got, chain.BreakSchema)
		}
	}
}

// A1089: schema_version is inside the hashed bytes, so a v3 body re-labelled as v4 or v5 (or the reverse) with the column changed to match no longer hashes to
// the stored hash.
func TestReLabellingTheVersionBreaksTheHash(t *testing.T) {
	for _, c := range []struct {
		from, to string
		want     chain.BreakKind
	}{{"3.0", "4.0", chain.BreakHash}, {"4.0", "3.0", chain.BreakHash}, {"4.1", "4.2", chain.BreakHash}, {"3.0", "5.0", chain.BreakSchema}, {"5.0", "3.0", chain.BreakHash}} {
		r := rowOf(t, "GRANT_SPENT", c.from, c.from)
		var body map[string]any
		dec := json.NewDecoder(strings.NewReader(r.Body))
		dec.UseNumber()
		if err := dec.Decode(&body); err != nil {
			t.Fatal(err)
		}
		body["schema_version"] = c.to
		bj, _ := json.Marshal(body)
		r.Body, r.SchemaVersion = string(bj), c.to
		_, err := chain.VerifyRows("ten_ver", []chain.Row{r})
		if k := breakOf(t, err); k != c.want {
			t.Errorf("%s re-labelled %s: break %s, want %s (the version is inside the hashed bytes)", c.from, c.to, k, c.want)
		}
	}
}

// A1090 on the writer: a v3 type is written as "3.0", unchanged; a v4-only type as "4.0"; a caller may name a v4 minor; any other version, or a version that
// does not fit the type, is refused before the database is touched.
func TestTheWriterAcceptsV4AndKeepsV3(t *testing.T) {
	const tenant = "ten_wv"
	w := newWorld(t, tenant)
	base := func(typ, version string, n int) chain.Event {
		return chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution", EventType: typ,
			ObjectRef: fmt.Sprintf("grt_%04d", n), SchemaVersion: version, Payload: map[string]any{"n": n}}
	}
	w.append(t, base("GRANT_SPENT", "", 1))
	w.append(t, base("EFFECT_SLOT_RESERVED", "", 2))
	w.append(t, base("VERIFICATION_READ", "4.2", 3))
	w.append(t, base("WORK_ORDER_ISSUED", "4.3", 4))
	w.append(t, base("GRANT_SPENT", "3.0", 5))
	rs, err := w.admin.Query(ctx(t), `SELECT seq, schema_version, body::text FROM record_event WHERE tenant_id = $1 ORDER BY seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var got []string
	for rs.Next() {
		var seq int64
		var column, raw string
		if err := rs.Scan(&seq, &column, &raw); err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal([]byte(raw), &body); err != nil || body["schema_version"] != column {
			t.Fatalf("seq %d: the body says %v, the column %s (%v)", seq, body["schema_version"], column, err)
		}
		got = append(got, column)
	}
	rs.Close()
	if want := []string{"3.0", "4.0", "4.2", "4.3", "3.0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stored versions %v, want %v", got, want)
	}
	if n, err := chain.Verify(ctx(t), w.admin, tenant); err != nil || n != 5 {
		t.Fatalf("Verify = %d, %v; want 5, nil", n, err)
	}

	refused := []struct{ name, typ, version string }{
		{"a v4-only type named as v3", "EFFECT_SLOT_RESERVED", "3.0"},
		{"v5", "GRANT_SPENT", "5.0"},
		{"v2", "GRANT_SPENT", "2.0"},
		{"a malformed minor", "GRANT_SPENT", "4.x"},
		{"a minor with a sign", "GRANT_SPENT", "4.-1"},
		{"a type no version has", "NOT_A_TYPE", "4.0"},
	}
	for _, c := range refused {
		tx, err := w.pool(tenant).Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		_, err = w.app.Append(ctx(t), tx, base(c.typ, c.version, 9))
		_ = tx.Rollback(ctx(t))
		if err == nil {
			t.Errorf("%s: appended, want a refusal", c.name)
		}
	}
}
