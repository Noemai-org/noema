package events_test

// A998 (CON-07 sse-event.v2, AMB-04): a clarification event may carry a clarification-view.v1 `view` in place of a card. The handler frames it as the same `clarification` event, sets
// the event name and the schema version itself, applies the same rules as for every event (a canonical instant, the byte bound, the digit rule on its question, a typed
// clarification ID that is never masked) and refuses an event that carries both a card and a view. REQ-UI-001, REQ-UI-002, REQ-SEC-003; INV-14, AGENT-13, AGENT-15.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func viewEvent(cursor int64, question, id string) events.Event {
	return events.Event{Cursor: cursor, ClarificationView: &contracts.SseEventV2ClarificationView{At: contracts.CommonV2Timestamp(stamp(cursor)), View: contracts.ClarificationViewV1{
		SchemaVersion: "1.0", ClarificationId: contracts.CommonV1ClarificationId(id), Question: question, SlotType: contracts.IntentSlotV2SlotTypeResource, AcceptedInput: contracts.ClarificationViewV1AcceptedInputTEXT}}}
}

func TestAClarificationViewIsFramedAsAClarificationEventWithItsViewAndNoCard(t *testing.T) { // A998
	f := &fakeFeed{batches: []events.Batch{{Events: []events.Event{viewEvent(1, "Which one do you mean?", "clr_0123456789ABCDEF")}, Done: true}}}
	body := newRig(t, f, nil).get(path, edgetest.Tenant, session.RoleEndUser, nil).Body.String()
	want := "id: 1\nevent: clarification\ndata: {\"event\":\"clarification\",\"schema_version\":\"1.0\",\"at\":\"2026-11-12T09:00:01Z\",\"view\":" +
		`{"schema_version":"1.0","clarification_id":"clr_0123456789ABCDEF","question":"Which one do you mean?","slot_type":"Resource","accepted_input":"TEXT"}}` + "\n\n"
	if body != want {
		t.Fatalf("body:\n%q\nwant:\n%q", body, want)
	}
	if strings.Contains(body, `"card"`) {
		t.Error("a view event carries a card")
	}
}

func TestTheEventAndSchemaVersionOfAViewEventAreTheHandlersOwn(t *testing.T) { // A998
	e := viewEvent(1, "Which one?", "clr_AA11")
	e.ClarificationView.Event, e.ClarificationView.SchemaVersion = "answer", "9.9"
	body := newRig(t, &fakeFeed{batches: []events.Batch{{Events: []events.Event{e}, Done: true}}}, nil).get(path, edgetest.Tenant, session.RoleEndUser, nil).Body.String()
	if !strings.HasPrefix(body, "id: 1\nevent: clarification\ndata: {\"event\":\"clarification\",\"schema_version\":\"1.0\",") {
		t.Fatalf("%q", body)
	}
}

func TestABadViewEventIsAnErrorEventAndNothingOfItIsWritten(t *testing.T) { // A998
	bad := map[string]events.Event{}
	bad["a digit run in the question"] = viewEvent(1, "Is account 0123456789 the one?", "clr_AA11")
	bad["an ID that is not a clarification ID"] = viewEvent(1, "Which one?", "acct_0123456789")
	e := viewEvent(1, "Which one?", "clr_AA11")
	e.ClarificationView.At = ""
	bad["no instant"] = e
	e = viewEvent(1, "Which one?", "clr_AA11")
	e.ClarificationView.View.SlotType = "debug_slot"
	bad["a slot type outside the contract"] = e
	e = viewEvent(1, "Which one?", "clr_AA11")
	e.ClarificationView.View.AcceptedInput = "SHELL"
	bad["an accepted input outside the contract"] = e
	bad["an event over the byte bound"] = viewEvent(1, strings.Repeat("a", 4096), "clr_AA11")
	both := clarification(1, "Which one?", "clr_AA11")
	both.ClarificationView = viewEvent(1, "Which one?", "clr_AA11").ClarificationView
	bad["both a card and a view"] = both
	for name, b := range bad {
		body := newRig(t, &fakeFeed{batches: []events.Batch{{Events: []events.Event{b}, Done: true}}}, nil).get(path, edgetest.Tenant, session.RoleEndUser, nil).Body.String()
		if !isFault(body, "INTERNAL_SAFETY_BLOCK") {
			t.Errorf("%s: %q", name, body)
		}
	}
}

func TestAViewsClarificationIDWithALongDigitRunIsNotMasked(t *testing.T) { // A998, as for a card (A154)
	f := &fakeFeed{batches: []events.Batch{{Events: []events.Event{viewEvent(1, "Which one do you mean?", "clr_0123456789ABCDEF")}, Done: true}}}
	body := newRig(t, f, nil).get(path, edgetest.Tenant, session.RoleEndUser, nil).Body.String()
	if !strings.Contains(body, `"clarification_id":"clr_0123456789ABCDEF"`) {
		t.Fatalf("%q", body)
	}
}
