package reconstruct

// REC-14 slice 2 (a) (A1546, A1752; REQ-AUD-001, REQ-AUD-003; INV-09, INV-10): the reconstruction shows which rules of which policy version the decision applied. Trust writes one
// POLICY_EVALUATED for each policy version, so each item names its own version and its own rules. An older event that names no rule shows none: the member is absent, never an empty list that
// reads as "no rule applied". SYNTHETIC data only.

import (
	"reflect"
	"strings"
	"testing"
)

const policyDecision = "dec_synth0008"

func policyEvent(id string, payload map[string]any) stored {
	return stored{id: id, eventType: "POLICY_EVALUATED", objectRef: policyDecision, writtenBy: "core-trust", at: "2026-12-10T09:00:00Z", payload: payload}
}

func policyPayload(version string, rules ...any) map[string]any {
	return map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@" + version, "rule_ids": rules}
}

// REQ-AUD-001, INV-09: two versions of one policy are two items, each with its own rules, in chain order.
func TestADecisionUnderTwoPolicyVersionsShowsEachWithItsOwnRules(t *testing.T) {
	items, err := project([]stored{
		policyEvent("recev_01", policyPayload("3.1", "test.pol.default.permit_case_writes", "test.pol.workflow.case_dedupe")),
		policyEvent("recev_02", policyPayload("3.2", "test.pol.default.confirm_case_writes")),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		event, version string
		rules          []string
	}{
		{"recev_01", "test.pol@3.1", []string{"test.pol.default.permit_case_writes", "test.pol.workflow.case_dedupe"}},
		{"recev_02", "test.pol@3.2", []string{"test.pol.default.confirm_case_writes"}},
	}
	if len(items) != len(want) {
		t.Fatalf("%d items, want one for each of the two policy versions", len(items))
	}
	for i, w := range want {
		f := items[i].value["facts"].(map[string]any)
		if items[i].section != secPolicy || items[i].value["basis"] != basisRule || items[i].value["record_event_id"] != w.event || f["policy_version"] != w.version {
			t.Errorf("item %d: %v, want version %s of event %s in POLICY", i, items[i], w.version, w.event)
		}
		if !reflect.DeepEqual(f["rule_ids"], w.rules) {
			t.Errorf("item %d: rule_ids %v, want %v", i, f["rule_ids"], w.rules)
		}
	}
}

// A1752, INV-10: an event written before the rules were recorded shows them as absent.
func TestAnOlderPolicyEventWithoutRuleIDsShowsThemAsAbsent(t *testing.T) {
	f := factsOf(t, []stored{policyEvent("recev_01", map[string]any{"policy_id": "test.pol", "policy_version": "3"})})
	if _, there := f["rule_ids"]; there {
		t.Errorf("facts %v: an event that names no rules was shown with rule_ids", f)
	}
	if f["policy_id"] != "test.pol" || f["policy_version"] != "3" {
		t.Errorf("facts %v: the older event lost what it does hold", f)
	}
}

// A1752: rule_ids is the only member the projection gains. Anything else in the payload stays unserved.
func TestThePolicyItemServesTheRuleIDsAndNothingElseNew(t *testing.T) {
	p := policyPayload("3.1", "test.pol.default.permit_case_writes")
	p["reason_codes"] = []any{"test.reason.permitted"}
	p["rules"], p["effects"], p["control_refs"], p["evaluation_set"] = []any{"text of a rule"}, []any{"PERMIT"}, []any{"CTRL-7"}, "eval"
	f := factsOf(t, []stored{policyEvent("recev_01", p)})
	want := map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@3.1", "reason_codes": []string{"test.reason.permitted"}, "rule_ids": []string{"test.pol.default.permit_case_writes"}}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("facts %v, want exactly %v", f, want)
	}
}

// REQ-AUD-003: a rule list the Record cannot mean is refused, never served: an empty one would claim that a version was applied with no rule.
func TestRuleIDsThatAreNotAListOfRuleIDsAreRefused(t *testing.T) {
	tooMany := make([]any, maxFactList+1)
	for i := range tooMany {
		tooMany[i] = "test.pol.default.permit_case_writes"
	}
	for name, bad := range map[string]any{
		"empty list": []any{}, "null": nil, "a string": "test.pol.default.permit_case_writes", "free text": []any{"they said yes"}, "an empty ID": []any{""},
		"not a string": []any{true}, "one bad among good": []any{"test.pol.default.permit_case_writes", "Test.Pol"}, "a nested list": []any{[]any{"test.pol.a"}}, "too many": tooMany,
	} {
		if _, err := project([]stored{policyEvent("recev_01", map[string]any{"rule_ids": bad})}); err == nil {
			t.Errorf("%s: rule_ids %v was served", name, bad)
		}
	}
	full := tooMany[:maxFactList]
	if _, err := project([]stored{policyEvent("recev_01", map[string]any{"rule_ids": full})}); err != nil {
		t.Errorf("a list of %d rules, the most the contract allows, was refused: %v", maxFactList, err)
	}
}

// REQ-AUD-003 "Masked", A331: a rule ID is no exemption from masking.
func TestALongDigitRunInARuleIDIsMasked(t *testing.T) {
	f := factsOf(t, []stored{policyEvent("recev_01", policyPayload("3.1", "test.pol.r0123456789"))})
	got, _ := f["rule_ids"].([]string)
	if len(got) != 1 || strings.Contains(got[0], "0123456789") || !strings.HasSuffix(got[0], "6789") {
		t.Errorf("rule_ids %v, want the digit run masked to its last four", got)
	}
}

// A1110, A1752: the payloads the audit principal is served do not gain the event. No contract defines its payload, so the view holds none, and rule_ids is a fact of POLICY only.
func TestTheAuditPayloadsDoNotGainThePolicyEvent(t *testing.T) {
	rows := memChain(t, "ten_synth01", "corr_policy", []memEvent{{"core-trust", "POLICY_EVALUATED", policyDecision, policyPayload("3.1", "test.pol.default.permit_case_writes")}})
	raw := served(t, rows, "ten_synth01", "corr_policy", Options{Payloads: true}).Body
	if n := len(decodeBody(t, raw).Payloads); n != 0 {
		t.Errorf("%d payloads served, want none", n)
	}
	if n := strings.Count(string(raw), `"rule_ids"`); n != 1 {
		t.Errorf("rule_ids is in the body %d times, want once, in the POLICY section", n)
	}
}
