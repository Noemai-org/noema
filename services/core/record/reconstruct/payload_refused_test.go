package reconstruct

import (
	"reflect"
	"testing"
)

// TRU-14 (A205 Q4, A1110; REQ-AUD-003, REQ-TRU-001; AGENT-13, AGENT-15): the payload of TRUST_REFUSED under record-event.v4 minor 4.11, and one reason code more at 4.14 (A2285). SYNTHETIC data only.

func TestATrustRefusalIsServedInTheTimelineAndAsAPayloadAndIsNoSecondDecision(t *testing.T) {
	stored := validPayloads()["TRUST_REFUSED"]
	rows := memChain(t, "ten_synth01", "corr_ref00001", []memEvent{
		{"core-trust", "DECISION_MADE", "dec_synth0001", map[string]any{"decision_outcome": "REJECT", "decision_id": "dec_synth0001", "reason_codes": []any{"NOT_AUTHORIZED"}}},
		{"core-trust", "TRUST_REFUSED", "dec_synth0001", stored},
	})
	b := decodeBody(t, served(t, rows, "ten_synth01", "corr_ref00001", Options{Payloads: true}).Body)
	if len(b.Events) != 2 || b.Events[1].EventType != "TRUST_REFUSED" {
		t.Errorf("events %+v, want the decision and its refusal", b.Events)
	}
	if len(b.Payloads) != 2 || b.Payloads[0].EventType != "DECISION_MADE" || b.Payloads[1].EventType != "TRUST_REFUSED" || !reflect.DeepEqual(b.Payloads[1].Payload, stored) { // the decision (4.16) and its refusal
		t.Errorf("payloads %+v, want the decision's and %v", b.Payloads, stored)
	}
	if _, projected := projections["TRUST_REFUSED"]; projected { // the DECISION section holds the decision, once: a reader takes the last item of it for the outcome
		t.Error("the refusal is projected into a section beside its own decision")
	}
}

func TestATrustRefusalWithNoCodedReasonIsNeverServed(t *testing.T) { // AGENT-13: never served in part, never free text
	for name, reasons := range map[string][]any{"none": {}, "text": {"the user said so"}, "twice": {"NOT_AUTHORIZED", "NOT_AUTHORIZED"}} {
		out, defined := servePayload("TRUST_REFUSED", with(validPayloads()["TRUST_REFUSED"], "reason_codes", reasons))
		if !defined || !out.omitted || out.payload != nil {
			t.Errorf("%s: %+v (defined %v), want the payload omitted", name, out, defined)
		}
	}
}
