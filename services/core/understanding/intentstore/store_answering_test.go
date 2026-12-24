package intentstore_test

// A795 item 3 (interim, relayed; A563, A743, A786; REQ-AMB-004, REQ-AUD-001; INV-12, AGENT-13): the version an answered clarification makes is saved with the Record event
// CLARIFICATION_ANSWERED in the same transaction, the answer's event first, then INTENT_ADMITTED, then the row. Nothing of the answer's text is in the event: its ids only. If any
// part fails, no part stands. All data is SYNTHETIC.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

const clr = "clr_01J9X4"

func TestSaveAnsweringAppendsTheAnswerThenTheAdmissionAndStoresTheRowInOneTransaction(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	a := admitted(tenantA, "int_01J9X3", 2, corr1)
	ref, err := s.SaveAnswering(ctx(t), actor, a, intentstore.Answered{ClarificationID: clr})
	if err != nil {
		t.Fatal(err)
	}
	evs := record(t, w)
	if len(evs) != 3 || evs[1].EventType != "CLARIFICATION_ANSWERED" || evs[2].EventType != "INTENT_ADMITTED" {
		t.Fatalf("the Record holds %+v; want INTENT_ADMITTED (v1), then CLARIFICATION_ANSWERED, then INTENT_ADMITTED (v2)", evs)
	}
	ans := evs[1]
	if ans.WrittenBy != "core-workflows" || ans.Actor != actor || ans.ObjectRef != clr || ans.Corr != corr1 || ans.Payload["clarification_id"] != clr {
		t.Errorf("answer event %+v", ans)
	}
	if len(ans.Payload) != 1 {
		t.Errorf("answer payload %v; want the clarification id alone (no text, AGENT-13)", ans.Payload)
	}
	if evs[2].EventID != ref.EventID || w.count("admitted_intent") != 2 {
		t.Errorf("ref %+v events %+v rows %d", ref, evs, w.count("admitted_intent"))
	}
}

func TestAFailedAppendOrARefusedRowLeavesNeitherTheAnswerNorTheVersion(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	events, rows := w.count("record_event"), w.count("admitted_intent")
	a := admitted(tenantA, "int_01J9X3", 2, corr1)
	w.fail.set(true)
	if _, err := s.SaveAnswering(ctx(t), actor, a, intentstore.Answered{ClarificationID: clr}); err == nil {
		t.Fatal("saved although the Record refused the event")
	}
	w.fail.set(false)
	if w.count("record_event") != events || w.count("admitted_intent") != rows {
		t.Errorf("events %d (was %d) rows %d (was %d) after a refused append", w.count("record_event"), events, w.count("admitted_intent"), rows)
	}
	// The row is refused after both appends (the same version again): neither event stands.
	if _, err := s.SaveAnswering(ctx(t), actor, a, intentstore.Answered{ClarificationID: clr}); err != nil {
		t.Fatal(err)
	}
	events, rows = w.count("record_event"), w.count("admitted_intent")
	if _, err := s.SaveAnswering(ctx(t), actor, a, intentstore.Answered{ClarificationID: clr}); err == nil {
		t.Fatal("stored the same version twice")
	}
	if w.count("record_event") != events || w.count("admitted_intent") != rows {
		t.Errorf("events %d (was %d) rows %d (was %d) after a refused insert", w.count("record_event"), events, w.count("admitted_intent"), rows)
	}
}

func TestSaveAnsweringRefusesAnAnswerThatNamesNoClarificationBeforeAnythingIsWritten(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	events, rows := w.count("record_event"), w.count("admitted_intent")
	for name, id := range map[string]string{"empty": "", "wrong prefix": "int_01J9X4", "a space": "clr_ab cd", "too long": "clr_" + strings.Repeat("a", 33), "too short": "clr_a"} {
		if _, err := s.SaveAnswering(ctx(t), actor, admitted(tenantA, "int_01J9X3", 2, corr1), intentstore.Answered{ClarificationID: id}); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	if w.count("record_event") != events || w.count("admitted_intent") != rows {
		t.Errorf("a refused answer wrote events %d (was %d) or rows %d (was %d)", w.count("record_event"), events, w.count("admitted_intent"), rows)
	}
}

func TestSaveStillWritesNoAnswerEvent(t *testing.T) {
	w := newWorld(t)
	if _, err := w.store(tenantA).Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	for _, e := range record(t, w) {
		if e.EventType == "CLARIFICATION_ANSWERED" {
			t.Fatalf("Save wrote %+v: the answer event belongs to SaveAnswering alone", e)
		}
	}
}

// AMB-03 (US-11, REQ-AMB-006, REQ-AUD-001; EC-T06, EC-E16): an answer from another session records the resume first, in the answer's own transaction; a failure leaves none of it.
func TestAMB03AnAnswerFromAnotherSessionRecordsTheResumeInItsOwnTransaction(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	a, ans := admitted(tenantA, "int_01J9X3", 2, corr1), intentstore.Answered{ClarificationID: clr, Resumed: true}
	w.fail.set(true)
	if _, err := s.SaveAnswering(ctx(t), actor, a, ans); err == nil {
		t.Fatal("saved although the Record refused the event")
	}
	w.fail.set(false)
	if w.count("record_event") != 1 || w.count("admitted_intent") != 1 {
		t.Fatalf("%d events, %d rows after a refused append; want version 1 alone", w.count("record_event"), w.count("admitted_intent"))
	}
	if _, err := s.SaveAnswering(ctx(t), actor, a, ans); err != nil {
		t.Fatal(err)
	}
	evs := record(t, w)
	if len(evs) != 4 || evs[1].EventType != "INVESTIGATION_RESUMED" || evs[2].EventType != "CLARIFICATION_ANSWERED" || evs[3].EventType != "INTENT_ADMITTED" {
		t.Fatalf("the Record holds %+v; want the resume, the answer, then the admission", evs)
	}
	if r := evs[1]; r.ObjectRef != "int_01J9X3" || r.Actor != actor || r.Corr != corr1 || len(r.Payload) != 2 || r.Payload["prior_intent_id"] != "int_01J9X3" || fmt.Sprint(r.Payload["prior_version"]) != "1" {
		t.Errorf("resume event %+v", r)
	}
	// The same version once more: the row is refused, so no event of the second answer stands, and it is told as an answer that came too late.
	if _, err := s.SaveAnswering(ctx(t), actor, a, ans); !errors.Is(err, intentstore.ErrMoved) || w.count("record_event") != 4 {
		t.Errorf("%v, %d events; want ErrMoved and the four", err, w.count("record_event"))
	}
	if _, err := s.SaveAnswering(ctx(t), actor, admitted(tenantA, "int_01J9X9", 1, corr1), ans); err == nil || w.count("record_event") != 4 {
		t.Errorf("a first version was resumed: %v", err)
	}
}
