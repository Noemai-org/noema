package reconstruct

import (
	"reflect"
	"strings"
	"testing"
)

// record-event.v4 minor 4.14 (A1956, A1957, TRU-15; REQ-AUD-003, A1110; AGENT-15): the payloads of PLAN_CREATED, CONFIRMATION_RECEIVED and EXPLANATION_RENDERED as the view serves them.
// SYNTHETIC data only.

func planPayload() map[string]any {
	return map[string]any{"plan_id": "pln_synth0001", "decision_id": "dec_synth0001", "plan_hash": digestA, "graph_id": "synth.graph", "graph_version": "1.0.0", "intent_node": "synth.item.check",
		"steps": []any{map[string]any{"step": jn("0"), "node_id": "read_item", "capability_id": "synth.cap.read_item"},
			map[string]any{"step": jn("1"), "node_id": "apply_effect", "capability_id": capA}},
		"admitting_edges": []any{map[string]any{"step_index": jn("1"), "from_node": "read_item", "to_node": "apply_effect"}}}
}

func confirmationPayload() map[string]any {
	return map[string]any{"confirmation_request_id": "cfr_synth0001", "confirmation_id": "cfe_synth0001", "accepted": true}
}

func approvalFacts() map[string]any {
	return map[string]any{"method": []any{"hwk", "user"}, "authenticated_at": tsA, "channel": "staff_console", "binding_hash": digestA,
		"sig": map[string]any{"key_id": "trust.ed25519.1", "value": strings.Repeat("ab", 64)}}
}

func explanationClaim(text string) map[string]any {
	return map[string]any{"text": text, "disclosed_refs": []any{}, "bound_fact_status": "KNOWN", "fact_ids": []any{"outcome.verdict"}, "fact_id": "outcome.verdict"}
}

func answerDoc() map[string]any {
	return map[string]any{"schema_version": "1.0", "found": []any{"The item was changed."},
		"not_known": []any{map[string]any{"what": "When the other system will show it.", "why": "It has not answered yet."}},
		"done":      map[string]any{"summary": "We checked the item again.", "verified": true},
		"advice":    map[string]any{"do": []any{"Keep this message."}, "do_not": []any{"Do not ask for it again."}},
		"next":      map[string]any{"what": "We will look again.", "when": "by 17:00 today"}}
}

func explanationPayload() map[string]any {
	return map[string]any{"claims": []any{explanationClaim("The change was made.")}, "validator_result": "PASSED", "template_id": "en/synth.done/DONE", "template_version": digestA, "answer": answerDoc()}
}

func mustServe(t *testing.T, eventType string, stored map[string]any) payloadOutcome {
	t.Helper()
	out, defined := servePayload(eventType, stored)
	if !defined || out.omitted || out.dropped != 0 {
		t.Fatalf("%s: defined %v, omitted %v, dropped %d", eventType, defined, out.omitted, out.dropped)
	}
	return out
}

func TestAPlanIsServedWithTheEdgesThatAdmittedItsStepsOrWithoutThem(t *testing.T) { // A1956
	for name, stored := range map[string]map[string]any{
		"one edge": planPayload(), "every step a root": with(planPayload(), "admitting_edges", []any{}), "edges not recorded": without(planPayload(), "admitting_edges", "graph_id"),
	} {
		if out := mustServe(t, "PLAN_CREATED", stored); !reflect.DeepEqual(out.payload, expectedServed(stored)) {
			t.Errorf("%s: served %v, want %v", name, out.payload, expectedServed(stored))
		}
	}
	edge := planPayload()["admitting_edges"].([]any)[0].(map[string]any)
	for name, edges := range map[string][]any{"an edge twice": {edge, edge}, "an edge with no source": {without(edge, "from_node")}, "a node that is text": {with(edge, "to_node", "the last step")}} {
		out, _ := servePayload("PLAN_CREATED", with(planPayload(), "admitting_edges", edges))
		if out.omitted || out.dropped != 1 || out.payload["admitting_edges"] != nil {
			t.Errorf("%s: %+v, want the plan without the edges", name, out)
		}
	}
}

func TestAConfirmationIsServedWithItsSignedApprovalWhole(t *testing.T) { // TRU-15: the audit principal checks the signature from what is served and from the event
	stored := with(confirmationPayload(), "approval", approvalFacts())
	if out := mustServe(t, "CONFIRMATION_RECEIVED", stored); !reflect.DeepEqual(out.payload, stored) {
		t.Errorf("served %v, want %v", out.payload, stored)
	}
	for name, sig := range map[string]map[string]any{
		"a shared key": {"key_id": "grant-hmac-2026-10", "value": strings.Repeat("ab", 64)}, "a digits-only value": {"key_id": "trust.ed25519.1", "value": strings.Repeat("12", 64)},
		"another identity": {"key_id": "core-execution.ed25519.1", "value": strings.Repeat("ab", 64)}, "a short value": {"key_id": "trust.ed25519.1", "value": "abab"},
	} {
		out, _ := servePayload("CONFIRMATION_RECEIVED", with(stored, "approval", with(approvalFacts(), "sig", sig)))
		if out.omitted || out.dropped != 1 || out.payload["approval"] != nil || out.payload["accepted"] != true {
			t.Errorf("%s: %+v, want the confirmation without an approval that cannot be checked", name, out)
		}
	}
}

func TestAnExplanationIsServedWithTheTextTheWriterStoresToday(t *testing.T) { // AGENT-15: recorder.go's payload, with no answer; A331: a whole money string is a claim
	for _, text := range []string{"The change was made.", "UAA 12,345.00", strings.Repeat("\u00e9", 300)} {
		stored := with(without(explanationPayload(), "answer"), "claims", []any{explanationClaim(text)})
		if out := mustServe(t, "EXPLANATION_RENDERED", stored); !reflect.DeepEqual(out.payload, stored) {
			t.Errorf("served %v, want %v", out.payload, stored)
		}
	}
	for _, text := range []string{"", strings.Repeat("x", 301), "item 1234567"} {
		out, _ := servePayload("EXPLANATION_RENDERED", with(explanationPayload(), "claims", []any{explanationClaim(text)}))
		if !out.omitted || out.payload != nil {
			t.Errorf("a claim of %d characters: %+v, want nothing served", len(text), out)
		}
	}
}

func TestAnAnswerOutsideItsContractIsNeverServedInPart(t *testing.T) { // A1957
	nine := make([]any, 9)
	for i := range nine {
		nine[i] = "One more."
	}
	for name, answer := range map[string]map[string]any{
		"a long number": with(answerDoc(), "found", []any{"Item 1234567 was changed."}), "too many findings": with(answerDoc(), "found", nine), "an empty text": with(answerDoc(), "found", []any{""}),
		"no next step": without(answerDoc(), "next"), "an unmasked reference": with(answerDoc(), "case_ref_masked", "REF-0001"),
	} {
		out, _ := servePayload("EXPLANATION_RENDERED", with(explanationPayload(), "answer", answer))
		if name == "an unmasked reference" { // an optional member of the answer: the rest is served without it
			if served, ok := out.payload["answer"].(map[string]any); !ok || served["case_ref_masked"] != nil {
				t.Errorf("%s: %+v", name, out)
			}
			continue
		}
		if out.omitted || out.dropped != 1 || out.payload["answer"] != nil || out.payload["claims"] == nil {
			t.Errorf("%s: %+v, want the claims without the answer", name, out)
		}
	}
	masked := with(answerDoc(), "case_ref_masked", "REF-\u20260001")
	mustServe(t, "EXPLANATION_RENDERED", with(explanationPayload(), "answer", masked))
}
