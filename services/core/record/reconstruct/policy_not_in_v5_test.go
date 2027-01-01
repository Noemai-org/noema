package reconstruct

import (
	"encoding/json"
	"testing"
)

// REQ-UI-001, INV-02, AGENT-27 (the Founder's ruling of 27 Dec 2026, option (b), and the probe of 28 Dec 2026): reconstruction.v5 names no POLICY_EVALUATED timeline or payload entry, because
// the payload holds core reason codes. The view must not build one; the event itself stays in `events`, where the chain's own record is. SYNTHETIC data only (AGENT-25).
func TestTheViewBuildsNoPolicyEvaluatedTimelineOrPayloadEntryForV5(t *testing.T) {
	rows := policyRow(t, "4.10", validPayloads()["POLICY_EVALUATED"])
	res := served(t, rows, "ten_synth01", "corr_pol00001", Options{Payloads: true})
	var b struct {
		Timeline []struct {
			EventType string `json:"event_type"`
		} `json:"timeline"`
	}
	if err := json.Unmarshal(res.Body, &b); err != nil {
		t.Fatal(err)
	}
	for _, e := range b.Timeline {
		if e.EventType == "POLICY_EVALUATED" {
			t.Errorf("the timeline names POLICY_EVALUATED: %s", res.Body)
		}
	}
	body := decodeBody(t, res.Body)
	for _, p := range body.Payloads {
		if p.EventType == "POLICY_EVALUATED" {
			t.Errorf("the payloads name POLICY_EVALUATED: %s", res.Body)
		}
	}
	if len(body.Events) != 1 || body.Events[0].EventType != "POLICY_EVALUATED" {
		t.Errorf("the event itself must stay in events, got %+v", body.Events)
	}
}
