package reconstruct

import (
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// TRU-08 (A1593, A1752, A1754; REQ-AUD-003, REQ-TRU-005; INV-09, AGENT-15): the payload of POLICY_EVALUATED under record-event.v4 minor 4.10, and an event of the type that was recorded as "3.0",
// before the minor defined the payload. SYNTHETIC data only.

// policyRow is a chain of one POLICY_EVALUATED event of the given version.
func policyRow(t *testing.T, version string, payload map[string]any) []chain.Row {
	t.Helper()
	ph, canon, err := chain.PayloadHash(payload)
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := canon.(string)
	prev := chain.GenesisHash("ten_synth01")
	ev := chain.Event{TenantID: "ten_synth01", CorrelationID: "corr_pol00001", WrittenBy: "core-trust", Actor: "core-trust", EventType: "POLICY_EVALUATED", ObjectRef: "dec_synth0001",
		Payload: payload, SchemaVersion: version}
	body := chain.Body(ev, "recev_pol0001", 1, prev, ph, time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))
	hash, err := chain.Hash(prev, body)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	return []chain.Row{{Seq: 1, EventID: "recev_pol0001", PrevHash: prev, Hash: hash, WrittenBy: ev.WrittenBy, Actor: ev.Actor, EventType: ev.EventType, ObjectRef: ev.ObjectRef,
		PayloadHash: ph, CorrelationID: ev.CorrelationID, SchemaVersion: version, Body: string(raw), Payload: &stored}}
}

func TestAPolicyEvaluationIsServedWithItsRulesWhicheverVersionRecordedIt(t *testing.T) { // A1754, INV-09: the first two-digit minor verifies as any other
	stored := validPayloads()["POLICY_EVALUATED"]
	for _, version := range []string{"3.0", "4.10", "4.14"} {
		res := served(t, policyRow(t, version, stored), "ten_synth01", "corr_pol00001", Options{Payloads: true})
		b := decodeBody(t, res.Body)
		if res.Omitted != 0 || res.Dropped != 0 || len(b.Payloads) != 1 || !reflect.DeepEqual(b.Payloads[0].Payload, stored) {
			t.Errorf("%s: served %+v (omitted %d, dropped %d), want %v", version, b.Payloads, res.Omitted, res.Dropped, stored)
		}
	}
}

func TestAPolicyEvaluationRecordedBeforeTheMinorStillVerifiesAndTheViewIsServed(t *testing.T) { // AGENT-15: the shape the older test data holds, with no rule
	rows := policyRow(t, "3.0", map[string]any{"policy_id": "test.policy.read_only", "policy_version": "3"})
	plain := served(t, rows, "ten_synth01", "corr_pol00001", Options{})
	res := served(t, rows, "ten_synth01", "corr_pol00001", Options{Payloads: true})
	if string(res.Body) != string(plain.Body) {
		t.Errorf("the body with payloads is %s, want the body without: %s", res.Body, plain.Body)
	}
	if res.Omitted != 1 { // the payload is not of the contract: it is left out whole and counted, never served short
		t.Errorf("omitted %d, want 1", res.Omitted)
	}
}

func TestAnEvaluationThatMatchedNoRuleIsServedWithItsEmptyList(t *testing.T) { // TRU-08, REQ-AUD-003: "evaluated, no rule matched" is shown as an empty list, never as nothing
	stored := map[string]any{"policy_id": "synth.pol", "policy_version": "synth.pol@3.1", "rule_ids": []any{}}
	res := served(t, policyRow(t, "4.14", stored), "ten_synth01", "corr_pol00001", Options{Payloads: true})
	b := decodeBody(t, res.Body)
	if res.Omitted != 0 || res.Dropped != 0 || len(b.Payloads) != 1 || !reflect.DeepEqual(b.Payloads[0].Payload, stored) {
		t.Errorf("served %+v (omitted %d, dropped %d), want %v", b.Payloads, res.Omitted, res.Dropped, stored)
	}
	out, defined := servePayload("POLICY_EVALUATED", map[string]any{"policy_id": "synth.pol", "policy_version": "synth.pol@3.1"})
	if !defined || !out.omitted || out.payload != nil {
		t.Errorf("no rule_ids at all: %+v (defined %v), want the payload omitted", out, defined)
	}
}

func TestAPolicyEvaluationWithARepeatedRuleOrTextIsNeverServed(t *testing.T) { // A1593
	for name, rules := range map[string][]any{
		"a rule twice":   {"synth.pol.rule", "synth.pol.rule"},
		"a rule as text": {"the default rule"},
	} {
		out, defined := servePayload("POLICY_EVALUATED", with(validPayloads()["POLICY_EVALUATED"], "rule_ids", rules))
		if !defined || !out.omitted || out.payload != nil {
			t.Errorf("%s: %+v (defined %v), want the payload omitted", name, out, defined)
		}
	}
}

func TestAReasonThatIsNoCodeIsDroppedAndTheRulesAreStillServed(t *testing.T) { // AGENT-13
	for _, reasons := range [][]any{{}, {"the user said so"}, {"NOT_AUTHORIZED", "NOT_AUTHORIZED"}} {
		out, _ := servePayload("POLICY_EVALUATED", with(validPayloads()["POLICY_EVALUATED"], "reason_codes", reasons))
		if out.omitted || out.dropped != 1 || out.payload["rule_ids"] == nil || out.payload["reason_codes"] != nil {
			t.Errorf("%v: %+v, want the rules without the reasons", reasons, out)
		}
	}
}
