package proposal_test

// BEN-39, A2277 (case 35): the agent sends the hold node's own time window, and Trust keeps its A1297 re-check. action-proposal.v1 carries scalar parameters only, so a
// TimeRef slot's window is one string: two RFC 3339 instants in UTC joined by "/" (the ISO 8601 interval form, from first), from <= to. The builder stores it as the
// intent-slot.v3 TimeRef shape, the string as its surface form. Anything else is refused, never guessed. SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

const timedPack = `{"pack_id":"work","pack_version":"1.0.0",
 "intent_nodes":[
  {"node_id":"work.item.hold","pack":"work","pack_version":"1.0.0","subject_slot":"item","outcome_definitions":["work.outcome.item.held"],
   "slots":[{"name":"item","type":"Resource","resource_kind":"work.item","required":true},
            {"name":"when","type":"TimeRef","required":true},
            {"name":"cap","type":"Reference","required":false,"references":"capability"}]}],
 "outcome_definitions":[{"outcome_id":"work.outcome.item.held"}],
 "capabilities":[{"capability_id":"work.cap.hold_item","expected_outcome":"work.outcome.item.held"}]}`

func timedBody(when string) string {
	return `{"request_id":"0b6f1c8e-4d7a-4b52-9a3e-2f1d5c6b7a80","capability_id":"work.cap.hold_item","target_ref":"work.item:IT-7","params":{"when":` + when + `}}`
}

func TestA2277AWindowParameterFillsTheTimeSlot(t *testing.T) {
	b, err := proposal.NewBuilder([]byte(timedPack))
	if err != nil {
		t.Fatal(err)
	}
	const window = "2026-09-30T00:00:00Z/2026-10-01T23:59:59.5Z"
	built, err := b.Build(proposalOf(t, timedBody(`"`+window+`"`)), agent(), ref)
	if err != nil {
		t.Fatalf("a well-formed window is refused: %v", err)
	}
	raw, err := json.Marshal(built)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Slots map[string]json.RawMessage `json:"slots"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var slot struct {
		Type        string   `json:"type"`
		Status      string   `json:"status"`
		Window      []string `json:"window"`
		SurfaceForm string   `json:"surface_form"`
	}
	if err := json.Unmarshal(doc.Slots["when"], &slot); err != nil {
		t.Fatalf("no time slot in %s: %v", raw, err)
	}
	if slot.Type != "TimeRef" || slot.Status != "RESOLVED" || len(slot.Window) != 2 || slot.Window[0] != "2026-09-30T00:00:00Z" ||
		slot.Window[1] != "2026-10-01T23:59:59.5Z" || slot.SurfaceForm != window {
		t.Fatalf("the time slot is %+v, want TimeRef RESOLVED [from, to] with the string as its surface form", slot)
	}
}

func TestA2277AWindowThatIsNotExactlyTwoUTCInstantsIsRefused(t *testing.T) {
	b, err := proposal.NewBuilder([]byte(timedPack))
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		when   string
		reason proposal.Reason
	}{
		"one instant":             {`"2026-09-30T00:00:00Z"`, proposal.ReasonParamValue},
		"three parts":             {`"2026-09-30T00:00:00Z/2026-10-01T00:00:00Z/2026-10-02T00:00:00Z"`, proposal.ReasonParamValue},
		"from after to":           {`"2026-10-01T00:00:00Z/2026-09-30T00:00:00Z"`, proposal.ReasonParamValue},
		"an offset, not UTC":      {`"2026-09-30T00:00:00+01:00/2026-10-01T00:00:00Z"`, proposal.ReasonParamValue},
		"a date only":             {`"2026-09-30/2026-10-01"`, proposal.ReasonParamValue},
		"an impossible date":      {`"2026-02-30T00:00:00Z/2026-03-01T00:00:00Z"`, proposal.ReasonParamValue},
		"an ISO duration":         {`"2026-09-30T00:00:00Z/P1D"`, proposal.ReasonParamValue},
		"spaces around the slash": {`"2026-09-30T00:00:00Z / 2026-10-01T00:00:00Z"`, proposal.ReasonParamValue},
		"an empty side":           {`"/2026-10-01T00:00:00Z"`, proposal.ReasonParamValue},
		"an integer":              {`1727654400`, proposal.ReasonParamType},
		"a boolean":               {`true`, proposal.ReasonParamType},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := b.Build(proposalOf(t, timedBody(tc.when)), agent(), ref)
			var be *proposal.Error
			if !errors.As(err, &be) || be.Reason != tc.reason {
				t.Fatalf("err %v, want %s", err, tc.reason)
			}
		})
	}
}
