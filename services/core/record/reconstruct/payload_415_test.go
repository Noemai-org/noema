package reconstruct

import (
	"encoding/json"
	"reflect"
	"testing"
)

// record-event.v4 minor 4.15 (A2156, A2157; TRU-14; REQ-TRU-001, REQ-EXP-003, REQ-AUD-003, INV-13; A1110, AGENT-13, AGENT-15): the refusal with no admitted intent, the summary of a principal's
// refusals and the explanation of a refusal that has no claim, as the view serves them. SYNTHETIC data only.

func refusedNoIntentPayload() map[string]any {
	return map[string]any{"reason_codes": []any{"INTENT_INVALID"}, "principal_ref": "usr_synth0001", "reference_hash": digestA}
}

func refusedSummaryPayload() map[string]any {
	return map[string]any{"principal_ref": "usr_synth0001", "refused_count": jn("12345"), "counted_from": tsA, "counted_to": tsB}
}

func noClaimPayload() map[string]any {
	return map[string]any{"decision_id": "dec_synth0001", "claims": []any{}, "validator_result": "PASSED", "template_id": "en/synth.no/NOT_DONE", "template_version": digestA}
}

func TestEachFormOfMinor415IsServedWholeAndByItsOwnMembers(t *testing.T) { // A2156, A2157, A1110
	for name, tc := range map[string]struct {
		eventType string
		stored    map[string]any
	}{
		"no intent": {"TRUST_REFUSED", refusedNoIntentPayload()}, "summary": {"TRUST_REFUSED", refusedSummaryPayload()}, "no claim": {"EXPLANATION_RENDERED", noClaimPayload()},
		"no claim, with the answer": {"EXPLANATION_RENDERED", with(noClaimPayload(), "answer", answerDoc())},
	} {
		if out := mustServe(t, tc.eventType, tc.stored); !reflect.DeepEqual(out.payload, expectedServed(tc.stored)) {
			t.Errorf("%s: served %v, want %v", name, out.payload, expectedServed(tc.stored))
		}
		out, _ := servePayload(tc.eventType, with(tc.stored, "reference", "int_synth0001@1", "note", "the user said so"))
		if !reflect.DeepEqual(out.payload, expectedServed(tc.stored)) {
			t.Errorf("%s: a raw reference or a free text was served: %+v", name, out)
		}
	}
}

func TestAFormOfMinor415OutsideItsContractIsNeverServed(t *testing.T) {
	for name, tc := range map[string]struct {
		eventType string
		stored    map[string]any
	}{
		"a raw reference as the hash":   {"TRUST_REFUSED", with(refusedNoIntentPayload(), "reference_hash", "int_synth0001@1")},
		"no code":                       {"TRUST_REFUSED", with(refusedNoIntentPayload(), "reason_codes", []any{})},
		"no principal":                  {"TRUST_REFUSED", without(refusedNoIntentPayload(), "principal_ref")},
		"a count of none":               {"TRUST_REFUSED", with(refusedSummaryPayload(), "refused_count", jn("0"))},
		"a summary with no period":      {"TRUST_REFUSED", without(refusedSummaryPayload(), "counted_from")},
		"a claim beside the decision":   {"EXPLANATION_RENDERED", with(noClaimPayload(), "claims", []any{explanationClaim("It is done.")})},
		"no claim and no decision":      {"EXPLANATION_RENDERED", without(noClaimPayload(), "decision_id")},
		"no claim and a null decision":  {"EXPLANATION_RENDERED", with(noClaimPayload(), "decision_id", nil)},
		"no claim list at all":          {"EXPLANATION_RENDERED", without(noClaimPayload(), "claims")},
		"a text where the list belongs": {"EXPLANATION_RENDERED", with(noClaimPayload(), "claims", []any{"It is done."})},
	} {
		if out, _ := servePayload(tc.eventType, tc.stored); !out.omitted || out.payload != nil {
			t.Errorf("%s: %+v, want nothing served", name, out)
		}
	}
}

// A2157: the event names its template and its decision and adds no claim to the EXPLANATION section, so nothing there has an empty fact status; the rest of the case is still reconstructed.
func TestAnExplanationWithNoClaimAddsNoItemToTheExplanationSection(t *testing.T) {
	body := served(t, memChain(t, "ten_synth01", "corr_ref00001", []memEvent{
		{"core-trust", "DECISION_MADE", "dec_synth0001", map[string]any{"decision_outcome": "REJECT", "decision_id": "dec_synth0001", "reason_codes": []any{"NOT_AUTHORIZED"}}},
		{"core-explainer", "EXPLANATION_RENDERED", "exp_synth0001", noClaimPayload()},
	}), "ten_synth01", "corr_ref00001", Options{Payloads: true}).Body
	b := decodeBody(t, body)
	if len(b.Events) != 2 || len(b.Payloads) != 2 || b.Payloads[0].EventType != "DECISION_MADE" || b.Payloads[1].Payload["decision_id"] != "dec_synth0001" { // the decision has a served payload since minor 4.16 (A2026), so its payload comes first and the explanation's second
		t.Fatalf("events %+v payloads %+v", b.Events, b.Payloads)
	}
	var doc struct {
		Sections []struct {
			Kind  string            `json:"kind"`
			Items []json.RawMessage `json:"items"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || len(doc.Sections) == 0 {
		t.Fatalf("sections of the body: %d, %v", len(doc.Sections), err)
	}
	for _, s := range doc.Sections {
		if s.Kind == "EXPLANATION" && len(s.Items) != 0 {
			t.Errorf("the explanation section holds %s", s.Items)
		}
	}
}

// A2156: a refusal with no intent stands alone in its correlation, with no decision beside it, and the case is still reconstructed.
func TestARefusalWithNoIntentIsServedInTheTimelineWithNoDecision(t *testing.T) {
	b := decodeBody(t, served(t, memChain(t, "ten_synth01", "corr_ref00001", []memEvent{
		{"core-trust", "TRUST_REFUSED", "ref_synth0001", refusedNoIntentPayload()}, {"core-trust", "TRUST_REFUSED", "ref_synth0002", refusedSummaryPayload()},
	}), "ten_synth01", "corr_ref00001", Options{Payloads: true}).Body)
	if len(b.Events) != 2 || len(b.Payloads) != 2 || b.Payloads[0].Payload["reference_hash"] != digestA || b.Payloads[0].Payload["decision_id"] != nil {
		t.Errorf("events %+v payloads %+v", b.Events, b.Payloads)
	}
}
