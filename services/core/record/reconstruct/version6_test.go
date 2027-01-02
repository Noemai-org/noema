package reconstruct

// EXP-01 (A2382, ruling 5 of 1 Jan 2027; REQ-AUD-003, REQ-UI-001; INV-02, INV-10, INV-11): the reader serves reconstruction.v6. The body says major 6, and its timeline holds no entry
// for POLICY_EVALUATED, the one event whose payload holds core reason codes: v5 and v6 refuse such an entry. The chain still holds the event and the events member still lists it; only the
// timeline, which the screens render, leaves it out. The rows are built and verified as the reader verifies them (memChain). SYNTHETIC data only (AGENT-25).

import (
	"encoding/json"
	"regexp"
	"testing"
)

func v6Story() []memEvent {
	return []memEvent{
		{by: "core-edge", typ: "SESSION_VALIDATED", ref: "ses_synth0001", payload: map[string]any{"channel": "TEXT", "locale": "en"}},
		{by: "core-trust", typ: "POLICY_EVALUATED", ref: "dec_synth0001", payload: validPayloads()["POLICY_EVALUATED"]},
		{by: "core-edge", typ: "INPUT_RECEIVED", ref: "req_synth0001", payload: map[string]any{"channel": "TEXT", "request_id": "req_synth0001"}},
	}
}

func servedV6(t *testing.T) map[string]any {
	t.Helper()
	rows := memChain(t, "ten_synth01", "corr_v6000001", v6Story())
	res, err := buildFromRows("ten_synth01", "corr_v6000001", rows, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(res.Body, &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestTheServedBodyIsOfMajorSix(t *testing.T) {
	v, _ := servedV6(t)["schema_version"].(string)
	if !regexp.MustCompile(`^6\.[0-9]+$`).MatchString(v) {
		t.Fatalf("schema_version %q is not of major 6", v)
	}
}

func TestThePolicyEvaluatedEventIsInTheEventsAndNotInTheTimeline(t *testing.T) {
	body := servedV6(t)
	events, _ := body["events"].([]any)
	timeline, _ := body["timeline"].([]any)
	inEvents := 0
	for _, e := range events {
		if e.(map[string]any)["event_type"] == "POLICY_EVALUATED" {
			inEvents++
		}
	}
	if inEvents != 1 || len(events) != 3 {
		t.Fatalf("the events member must list all 3 events including the policy one: got %d events, %d policy", len(events), inEvents)
	}
	for _, e := range timeline {
		if e.(map[string]any)["event_type"] == "POLICY_EVALUATED" {
			t.Fatalf("the timeline holds a POLICY_EVALUATED entry, which reconstruction.v5 and v6 refuse: %v", e)
		}
	}
	if len(timeline) != 2 {
		t.Fatalf("the timeline must hold one entry for each of the other two events, got %d", len(timeline))
	}
}

func TestEveryOtherTimelineEntryKeepsItsEventAndOrder(t *testing.T) {
	timeline, _ := servedV6(t)["timeline"].([]any)
	var got []string
	for _, e := range timeline {
		got = append(got, e.(map[string]any)["event_type"].(string))
	}
	if len(got) != 2 || got[0] != "SESSION_VALIDATED" || got[1] != "INPUT_RECEIVED" {
		t.Fatalf("timeline order %v", got)
	}
}
