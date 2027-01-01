package reconstruct

// REC-19 (A1110, A1114; REQ-AUD-003, REQ-AUD-004; INV-10, INV-11, INV-12): the view of a chain that holds the events of the governed write, the exposure meter, the post-remedy watch and the
// incident, whose types only record-event.v4 has. The chain writer still writes v3, so these rows are built by the chain's own Body and Hash and verified by chain.VerifyRows, exactly as the
// reader verifies what it reads; nothing here is mocked. The golden file is validated against reconstruction.v4 by tools/contracts/test_rec19_reconstruction_v4.py. SYNTHETIC data only.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

type memEvent struct {
	by, typ, ref string
	payload      map[string]any
}

// memChain builds the chain of one tenant: each event extends the one before it as the appender would, and the rows are what ReadChain returns.
func memChain(t *testing.T, tenantID, corr string, evs []memEvent) []chain.Row {
	t.Helper()
	prev := chain.GenesisHash(tenantID)
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	var rows []chain.Row
	for i, e := range evs {
		var payload any
		if e.payload != nil {
			payload = e.payload
		}
		ph, canon, err := chain.PayloadHash(payload)
		if err != nil {
			t.Fatal(err)
		}
		sv := chain.SchemaVersion
		if minor, ok := contracts.EventMinor(e.typ); ok {
			sv = minor // the version the contract table gives the type (A1136): the column and the signed body say the same
		}
		ce := chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: e.by, Actor: e.by, EventType: e.typ, ObjectRef: e.ref, Payload: payload, SchemaVersion: sv}
		if e.typ == "GRANT_VOIDED" {
			ce.Reason, _ = e.payload["reason"].(string) // record-event.v4 requires the reason on the event itself
		}
		id := fmt.Sprintf("recev_mem%04d", i)
		body := chain.Body(ce, id, int64(i+1), prev, ph, at.Add(time.Duration(i)*time.Second))
		hash, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		bodyJSON, err := crypto.CanonicalJSON(body)
		if err != nil {
			t.Fatal(err)
		}
		row := chain.Row{Seq: int64(i + 1), EventID: id, PrevHash: prev, Hash: hash, WrittenBy: e.by, Actor: e.by, EventType: e.typ, ObjectRef: e.ref, PayloadHash: ph,
			CorrelationID: corr, SchemaVersion: sv, Body: string(bodyJSON)}
		if s, ok := canon.(string); ok {
			row.Payload = &s
		}
		rows = append(rows, row)
		prev = hash
	}
	return rows
}

// payloadGovernedStory is one event of every type that has a contract-defined payload (thirty-two), beside events that have none, in the order the writers would write them.
func payloadGovernedStory() []memEvent {
	p := validPayloads()
	by := map[string]string{"EFFECT_SLOT_RESERVED": "core-execution", "EFFECT_SLOT_DISPATCHED": "core-execution", "EFFECT_SLOT_APPLIED": "core-execution", "EFFECT_SLOT_UNKNOWN": "core-execution",
		"EFFECT_SLOT_RELEASED": "core-trust", "CONNECTOR_QUALIFIED": "core-execution", "WORK_ORDER_ISSUED": "core-execution", "EXPOSURE_RESERVED": "core-trust", "EXPOSURE_RELEASED": "core-trust",
		"EXPOSURE_RECORDED": "core-trust", "POST_REMEDY_WATCH_OPENED": "core-outcome", "POST_REMEDY_WATCH_CLOSED": "core-outcome", "INCIDENT_OPENED": "core-outcome",
		"DISPATCH_ATTEMPTED": "core-execution", "GRANT_SPENT": "core-execution", "RECEIPT": "core-execution", "VERIFICATION_READ": "core-outcome", "VERDICT": "core-outcome",
		"WATCH_CREATED": "core-outcome", "RECOVERY_REQUESTED": "core-outcome", "REVALIDATION_FAILED": "core-execution", "GRANT_VOIDED": "core-execution", "CIRCUIT_STATE_CHANGED": "core-execution", "TRIPWIRE_FIRED": "core-execution",
		"POLICY_EVALUATED": "core-trust", "TRUST_REFUSED": "core-trust", "SLA_EVALUATED": "core-trust",
		"HANDOFF_OPENED": "admin", "PLAN_CREATED": "core-trust", "CONFIRMATION_RECEIVED": "core-trust", "EXPLANATION_RENDERED": "core-explainer", "POLICY_NO_RULE_MATCHED": "core-trust", "HOLD_DECISION_RECORDED": "admin", "CONNECTION_CHANGED": "core-edge"}
	ref := map[string]string{"EFFECT_SLOT_RESERVED": "grt_synth0001", "EFFECT_SLOT_DISPATCHED": "grt_synth0001", "EFFECT_SLOT_APPLIED": "grt_synth0001", "EFFECT_SLOT_UNKNOWN": "grt_synth0001",
		"EFFECT_SLOT_RELEASED": "grt_synth0002", "CONNECTOR_QUALIFIED": "con_synthcore", "WORK_ORDER_ISSUED": "grt_synth0002", "EXPOSURE_RESERVED": "dec_synth0001", "EXPOSURE_RELEASED": "dec_synth0001",
		"EXPOSURE_RECORDED": "dec_synth0001", "POST_REMEDY_WATCH_OPENED": "prw_synth0001", "POST_REMEDY_WATCH_CLOSED": "prw_synth0001", "INCIDENT_OPENED": "inc_synth0001",
		"DISPATCH_ATTEMPTED": "grt_synth0001", "GRANT_SPENT": "grt_synth0001", "RECEIPT": "grt_synth0001", "VERIFICATION_READ": "ver_synth0001", "VERDICT": "ver_synth0001",
		"WATCH_CREATED": "wat_synth0001", "RECOVERY_REQUESTED": "rrq_synth0001", "REVALIDATION_FAILED": "grt_synth0001", "GRANT_VOIDED": "grt_synth0001", "CIRCUIT_STATE_CHANGED": "cap_synthapply", "TRIPWIRE_FIRED": "cap_synthapply",
		"POLICY_EVALUATED": "dec_synth0001", "TRUST_REFUSED": "dec_synth0001", "SLA_EVALUATED": "corr_synth001",
		"HANDOFF_OPENED": "hof_synth0001", "PLAN_CREATED": "pln_synth0001", "CONFIRMATION_RECEIVED": "cfr_synth0001", "EXPLANATION_RENDERED": "exp_synth0001", "POLICY_NO_RULE_MATCHED": "dec_synth0002", "HOLD_DECISION_RECORDED": "hld_synth0001", "CONNECTION_CHANGED": "cnx_synth0001"}
	order := []string{"CONNECTOR_QUALIFIED", "EXPOSURE_RESERVED", "REVALIDATION_FAILED", "GRANT_VOIDED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED", "VERIFICATION_READ", "VERDICT",
		"WATCH_CREATED", "RECOVERY_REQUESTED", "EFFECT_SLOT_UNKNOWN", "EFFECT_SLOT_APPLIED", "EFFECT_SLOT_RELEASED", "WORK_ORDER_ISSUED", "POST_REMEDY_WATCH_OPENED", "POST_REMEDY_WATCH_CLOSED",
		"INCIDENT_OPENED", "EXPOSURE_RECORDED", "EXPOSURE_RELEASED", "CIRCUIT_STATE_CHANGED", "TRIPWIRE_FIRED", "POLICY_EVALUATED", "TRUST_REFUSED", "SLA_EVALUATED", "HANDOFF_OPENED",
		"PLAN_CREATED", "CONFIRMATION_RECEIVED", "EXPLANATION_RENDERED", "POLICY_NO_RULE_MATCHED", "HOLD_DECISION_RECORDED", "CONNECTION_CHANGED"}
	var out []memEvent
	for i, et := range order {
		stored := p[et]
		switch et {
		case "DISPATCH_ATTEMPTED":
			stored = with(stored, "logical_action", capA)
		case "RECEIPT":
			stored = with(stored, "execution_state", "ACKNOWLEDGED", "transport_result", "OK", "receipt_signature", "sigval")
		case "VERIFICATION_READ":
			stored = with(stored, "query", map[string]any{"by": "key"}, "items", []any{map[string]any{"k": "v"}})
		}
		out = append(out, memEvent{by[et], et, ref[et], stored})
		if i == 1 {
			out = append(out, memEvent{"core-evidence", "EVIDENCE_READ", "evr_synth0001", map[string]any{"fact_status": "KNOWN", "source": "synth-source"}})
		}
	}
	return out
}

// grantStory adds the events the projection needs around a dispatch and a receipt (the grant issued before the spend).
func grantStory() []memEvent {
	return append([]memEvent{{"core-trust", "GRANT_ISSUED", "grt_synth0001", map[string]any{"grant_id": "grt_synth0001", "capability_id": capA, "expires_at": "2026-12-11T00:00:00Z"}}},
		append(payloadGovernedStory(), memEvent{"core-trust", "DECISION_MADE", "dec_synth0001", map[string]any{"decision_outcome": "ALLOW", "decision_id": "dec_synth0001"}})...)
}

func served(t *testing.T, rows []chain.Row, tenantID, corr string, opts Options) Result {
	t.Helper()
	res, err := buildFromRows(tenantID, corr, rows, opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

type servedBody struct {
	Payloads []struct {
		RecordEventID string         `json:"record_event_id"`
		EventType     string         `json:"event_type"`
		Payload       map[string]any `json:"payload"`
	} `json:"payloads"`
	Events []struct {
		EventID   string `json:"event_id"`
		EventType string `json:"event_type"`
	} `json:"events"`
}

// decodeNumbers decodes JSON with its numbers kept as json.Number: the Record holds integers only, and a float is no part of the tests.
func decodeNumbers(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(v)
}

func decodeBody(t *testing.T, raw []byte) servedBody {
	t.Helper()
	var b servedBody
	if err := decodeNumbers(raw, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

// goldenUpdate reads the -update flag that reconstruct_test.go registers for the golden reconstructions: one flag, one binary.
func goldenUpdate() bool { f := flag.Lookup("update"); return f != nil && f.Value.String() == "true" }

// A1110: every event of a chain that has a contract-defined payload gets exactly one entry, in chain order, citing its event, with the members the contract defines; the events that have none get none.
func TestTheViewServesThePayloadOfEveryEventTypeThatHasOneInChainOrder(t *testing.T) {
	story := grantStory()
	rows := memChain(t, "ten_synth01", "corr_gov00001", story)
	res := served(t, rows, "ten_synth01", "corr_gov00001", Options{Payloads: true})
	if res.Dropped != 0 || res.Omitted != 0 {
		t.Fatalf("dropped %d omitted %d", res.Dropped, res.Omitted)
	}
	b := decodeBody(t, res.Body)
	if len(b.Payloads) != len(payloadAllow)-1 { // every served type but POLICY_EVALUATED, which reconstruction.v5 does not name (REQ-UI-001, the ruling of 27 Dec 2026)
		t.Fatalf("%d payloads, want %d (one per served event type but POLICY_EVALUATED)", len(b.Payloads), len(payloadAllow)-1)
	}
	pos := map[string]int{}
	for i, e := range b.Events {
		pos[e.EventID] = i
	}
	last := -1
	valid := validPayloads()
	for _, p := range b.Payloads {
		i, ok := pos[p.RecordEventID]
		if !ok || b.Events[i].EventType != p.EventType {
			t.Errorf("%s cites %s, which is not that event of the body", p.EventType, p.RecordEventID)
		}
		if i <= last {
			t.Errorf("%s is out of chain order", p.EventType)
		}
		last = i
		want := normaliseNumbers(expectedServed(valid[p.EventType]))
		if !reflect.DeepEqual(p.Payload, want) {
			t.Errorf("%s: served %v, want %v", p.EventType, p.Payload, want)
		}
	}
	for _, none := range []string{"GRANT_ISSUED", "EVIDENCE_READ", "DECISION_MADE"} {
		for _, p := range b.Payloads {
			if p.EventType == none {
				t.Errorf("%s has a payload in the answer", none)
			}
		}
	}
	for _, secret := range []string{"logical_action", `"by":"key"`, "sigval", "receipt_signature"} {
		if strings.Contains(string(res.Body), secret) {
			t.Errorf("the body carries %q, which the contract does not define as a payload member", secret)
		}
	}
}

// normaliseNumbers turns int64 into json.Number, the way decoding the body with UseNumber gives them.
func normaliseNumbers(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		switch x := v.(type) {
		case int64:
			out[k] = json.Number(strconv.FormatInt(x, 10))
		case map[string]any:
			out[k] = normaliseNumbers(x)
		case []any:
			items := make([]any, 0, len(x))
			for _, item := range x {
				items = append(items, normaliseNumbers(map[string]any{"item": item})["item"])
			}
			out[k] = items
		default:
			out[k] = v
		}
	}
	return out
}

// Without the option the body has no payloads member and is the body of Build, byte for byte; with it and nothing to serve there is no empty member either (a v3 reader keeps reading it).
func TestAViewWithNoPayloadsHasNoPayloadsMember(t *testing.T) {
	rows := memChain(t, "ten_synth01", "corr_none0001", []memEvent{
		{"core-evidence", "EVIDENCE_READ", "evr_synth0001", map[string]any{"fact_status": "KNOWN", "source": "synth-source"}},
		{"core-trust", "DECISION_MADE", "dec_synth0001", map[string]any{"decision_outcome": "ALLOW", "decision_id": "dec_synth0001"}},
	})
	for _, opts := range []Options{{}, {Payloads: true}} {
		res := served(t, rows, "ten_synth01", "corr_none0001", opts)
		var m map[string]json.RawMessage
		if err := json.Unmarshal(res.Body, &m); err != nil {
			t.Fatal(err)
		}
		if _, has := m["payloads"]; has {
			t.Errorf("options %+v: the body has a payloads member", opts)
		}
	}
	rows = memChain(t, "ten_synth01", "corr_gov00001", grantStory())
	plain := served(t, rows, "ten_synth01", "corr_gov00001", Options{})
	if bytes.Contains(plain.Body, []byte(`"payloads"`)) {
		t.Errorf("a body built without the option has payloads")
	}
}

// INV-11, A1110: the payload hash is checked before anything is served. A stored payload that is not the one hashed, a payload that is not JSON and a payload missing under a hash that
// commits to one each fail the chain: ErrIntegrity, no body.
func TestAPayloadThatIsNotTheHashedOneIsNeverServed(t *testing.T) {
	for name, mutate := range map[string]func(r *chain.Row){
		"a member changed": func(r *chain.Row) { s := strings.Replace(*r.Payload, `"attempt":1`, `"attempt":9`, 1); r.Payload = &s },
		"a member added":   func(r *chain.Row) { s := strings.Replace(*r.Payload, `{`, `{"extra":"x",`, 1); r.Payload = &s },
		"not JSON":         func(r *chain.Row) { s := "{"; r.Payload = &s },
	} {
		t.Run(name, func(t *testing.T) {
			rows := memChain(t, "ten_synth01", "corr_gov00001", grantStory())
			i := -1
			for j, r := range rows {
				if r.EventType == "GRANT_SPENT" {
					i = j
				}
			}
			mutate(&rows[i])
			res, err := buildFromRows("ten_synth01", "corr_gov00001", rows, Options{Payloads: true})
			if !errors.Is(err, ErrIntegrity) || res.Body != nil {
				t.Fatalf("err %v, body %d bytes; want ErrIntegrity and nothing", err, len(res.Body))
			}
		})
	}
}

// INV-12: a chain is the tenant's. Rows of another tenant's chain do not verify under this tenant, so nothing of them is served.
func TestTheRowsOfAnotherTenantServeNothing(t *testing.T) {
	rows := memChain(t, "ten_synth02", "corr_gov00001", grantStory())
	res, err := buildFromRows("ten_synth01", "corr_gov00001", rows, Options{Payloads: true})
	if !errors.Is(err, ErrIntegrity) || res.Body != nil {
		t.Fatalf("err %v, body %d bytes", err, len(res.Body))
	}
	if _, err := buildFromRows("ten_synth01", "corr_absent01", memChain(t, "ten_synth01", "corr_gov00001", grantStory()), Options{Payloads: true}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a correlation the chain does not hold: %v, want ErrNotFound", err)
	}
}

// The count of what was dropped and omitted is by event, never by value: a dispatch whose target reference holds a run of digits is omitted, and the count says one payload and one member.
func TestTheCountsAreOfMembersAndPayloadsNeverOfValues(t *testing.T) {
	story := grantStory()
	for i, e := range story {
		if e.typ == "DISPATCH_ATTEMPTED" {
			story[i].payload = with(e.payload, "target_ref", "synth.target:0123456789012345")
		}
		if e.typ == "POST_REMEDY_WATCH_CLOSED" {
			story[i].payload = with(e.payload, "result", "NO_LATE_SUCCESS")
		}
	}
	rows := memChain(t, "ten_synth01", "corr_gov00001", story)
	res := served(t, rows, "ten_synth01", "corr_gov00001", Options{Payloads: true})
	if res.Omitted != 1 || res.Dropped != 3 { // the dispatch (its member), the watch's incident and evidence hash (members that the contract refuses beside NO_LATE_SUCCESS)
		t.Errorf("omitted %d dropped %d, want 1 and 3", res.Omitted, res.Dropped)
	}
	if bytes.Contains(res.Body, []byte("0123456789012345")) {
		t.Errorf("the body carries the dropped value")
	}
	if got := len(decodeBody(t, res.Body).Payloads); got != len(payloadAllow)-2 { // and not POLICY_EVALUATED (v5 names none)
		t.Errorf("%d payloads served, want %d", got, len(payloadAllow)-2)
	}
}

// REQ-AUD-003 and the contract: the payloads of every event type, as served, are committed as a golden file that tools/contracts/test_rec19_reconstruction_v4.py validates against
// reconstruction.v4 (each entry, and each member against its definition). Update it only for an intended change: go test ./record/reconstruct/ -run Golden -update.
func TestThePayloadsOfEveryEventTypeMatchTheGoldenFile(t *testing.T) {
	rows := memChain(t, "ten_synth01", "corr_gov00001", grantStory())
	res := served(t, rows, "ten_synth01", "corr_gov00001", Options{Payloads: true})
	var doc struct {
		Payloads json.RawMessage `json:"payloads"`
	}
	if err := json.Unmarshal(res.Body, &doc); err != nil {
		t.Fatal(err)
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(doc.Payloads))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	got, err := crypto.CanonicalJSON(map[string]any{"payloads": v})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "payloads_served.json")
	if goldenUpdate() {
		if err := os.WriteFile(path, append(got, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden file (run with -update): %v", err)
	}
	if !bytes.Equal(append(got, '\n'), want) {
		t.Errorf("the served payloads differ from %s", path)
	}
}
