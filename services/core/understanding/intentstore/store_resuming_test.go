package intentstore_test

// A816 (the Architect, 1 Dec 2026; interim, relayed; REQ-INP-004, REQ-AUD-001; INV-12, EC-E16, AGENT-13): the version a follow-up makes is saved with the Record event
// INVESTIGATION_RESUMED in the same transaction, the resume first, then INTENT_ADMITTED, then the row, as CLARIFICATION_ANSWERED is (A795 item 3). The event names the investigation by the
// intent id and the prior version (derived from the saved version itself, so the event cannot disagree with the row) and carries nothing of the request. If any part fails, no part stands.
// All data is SYNTHETIC.

import (
	"reflect"
	"strings"
	"testing"
)

func TestSaveResumingAppendsTheResumeThenTheAdmissionAndStoresTheRowInOneTransaction(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	ref, err := s.SaveResuming(ctx(t), actor, admitted(tenantA, "int_01J9X3", 2, corr1))
	if err != nil {
		t.Fatal(err)
	}
	evs := record(t, w)
	if len(evs) != 3 || evs[1].EventType != "INVESTIGATION_RESUMED" || evs[2].EventType != "INTENT_ADMITTED" {
		t.Fatalf("the Record holds %+v; want INTENT_ADMITTED (v1), then INVESTIGATION_RESUMED, then INTENT_ADMITTED (v2)", evs)
	}
	res := evs[1]
	if res.WrittenBy != "core-workflows" || res.Actor != actor || res.ObjectRef != "int_01J9X3" || res.Corr != corr1 {
		t.Errorf("resume event %+v", res)
	}
	if want := map[string]any{"prior_intent_id": "int_01J9X3", "prior_version": float64(1)}; !reflect.DeepEqual(res.Payload, want) {
		t.Errorf("resume payload %v; want the prior's id and version alone %v (AGENT-13)", res.Payload, want)
	}
	if evs[2].EventID != ref.EventID || w.count("admitted_intent") != 2 {
		t.Errorf("ref %+v events %+v rows %d", ref, evs, w.count("admitted_intent"))
	}
}

func TestAFailedAppendOrARefusedRowLeavesNeitherTheResumeNorTheVersion(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	events, rows := w.count("record_event"), w.count("admitted_intent")
	a := admitted(tenantA, "int_01J9X3", 2, corr1)
	w.fail.set(true)
	if _, err := s.SaveResuming(ctx(t), actor, a); err == nil {
		t.Fatal("saved although the Record refused the event")
	}
	w.fail.set(false)
	if w.count("record_event") != events || w.count("admitted_intent") != rows {
		t.Errorf("events %d (was %d) rows %d (was %d) after a refused append", w.count("record_event"), events, w.count("admitted_intent"), rows)
	}
	if _, err := s.SaveResuming(ctx(t), actor, a); err != nil {
		t.Fatal(err)
	}
	events, rows = w.count("record_event"), w.count("admitted_intent")
	if _, err := s.SaveResuming(ctx(t), actor, a); err == nil {
		t.Fatal("stored the same version twice")
	}
	if w.count("record_event") != events || w.count("admitted_intent") != rows {
		t.Errorf("events %d (was %d) rows %d (was %d) after a refused insert: the resume must not stand without its version", w.count("record_event"), events, w.count("admitted_intent"), rows)
	}
}

func TestSaveResumingRefusesAVersionThatIsNotAFollowUpBeforeAnythingIsWritten(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	events, rows := w.count("record_event"), w.count("admitted_intent")
	first := admitted(tenantA, "int_01J9X3", 1, corr1) // version 1 resumes nothing
	wrongLink := admitted(tenantA, "int_01J9X3", 2, corr1)
	wrongLink.Supersedes = "int_01J9X3@2" // does not name the version before it
	otherID := admitted(tenantA, "int_01J9X3", 2, corr1)
	otherID.Supersedes = "int_01J9X4@1"
	noLink := admitted(tenantA, "int_01J9X3", 2, corr1)
	noLink.Supersedes = ""
	if _, err := s.SaveResuming(ctx(t), actor, first); err == nil {
		t.Error("version 1: saved")
	}
	if _, err := s.SaveResuming(ctx(t), actor, wrongLink); err == nil {
		t.Error("a link to the wrong version: saved")
	}
	if _, err := s.SaveResuming(ctx(t), actor, otherID); err == nil {
		t.Error("a link to another intent: saved")
	}
	if _, err := s.SaveResuming(ctx(t), actor, noLink); err == nil {
		t.Error("no link: saved")
	}
	if w.count("record_event") != events || w.count("admitted_intent") != rows {
		t.Errorf("a refused resume wrote events %d (was %d) or rows %d (was %d)", w.count("record_event"), events, w.count("admitted_intent"), rows)
	}
}

func TestSaveStillWritesNoResumeEvent(t *testing.T) {
	w := newWorld(t)
	if _, err := w.store(tenantA).Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	for _, e := range record(t, w) {
		if strings.Contains(e.EventType, "RESUMED") {
			t.Fatalf("Save wrote %+v: the resume event belongs to SaveResuming alone", e)
		}
	}
}
