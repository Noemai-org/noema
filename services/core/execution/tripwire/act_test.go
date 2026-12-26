package tripwire_test

// EXE-13 (CAP_BRAKE-03; REQ-EXE-008, REQ-OPS-002; INV-03; A1002): a firing engages its scope and records an incident, engage first; it never clears; a failure of one step does not undo or
// skip the others. SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
)

type step struct {
	op, rule, kind, key string
	already             bool
}

type fakeBrake struct {
	log     *[]step
	engaged map[string]bool
	failOn  map[string]error // scope key -> engage error
	recErr  error
}

func (f *fakeBrake) Engage(_ context.Context, _ string, s brake.Scope) (bool, error) {
	if err := f.failOn[s.Key]; err != nil {
		*f.log = append(*f.log, step{op: "engage-failed", kind: string(s.Kind), key: s.Key})
		return false, err
	}
	prev := f.engaged[s.Key]
	f.engaged[s.Key] = true
	*f.log = append(*f.log, step{op: "engage", kind: string(s.Kind), key: s.Key, already: prev})
	return prev, nil
}

func (f *fakeBrake) Incident(_ context.Context, fi tripwire.Firing, already bool) error {
	*f.log = append(*f.log, step{op: "incident", rule: fi.RuleID, kind: string(fi.Scope.Kind), key: fi.Scope.Key, already: already})
	return f.recErr
}

func world() (*fakeBrake, *[]step) {
	var log []step
	return &fakeBrake{log: &log, engaged: map[string]bool{}, failOn: map[string]error{}}, &log
}

func capScope(key string) brake.Scope { return brake.Scope{Kind: brake.Capability, Key: key} }

func TestAFiringEngagesItsScopeThenRecordsOneIncidentNamingTheRule(t *testing.T) { // CAP_BRAKE-03
	b, log := world()
	err := tripwire.Act(context.Background(), b, b, []tripwire.Firing{{RuleID: "rule_a", Scope: capScope("syn.cap.a")}, {RuleID: "rule_b", Scope: capScope("syn.cap.b")}})
	want := []step{
		{op: "engage", kind: "CAPABILITY", key: "syn.cap.a"}, {op: "incident", rule: "rule_a", kind: "CAPABILITY", key: "syn.cap.a"},
		{op: "engage", kind: "CAPABILITY", key: "syn.cap.b"}, {op: "incident", rule: "rule_b", kind: "CAPABILITY", key: "syn.cap.b"},
	}
	if err != nil || !reflect.DeepEqual(*log, want) {
		t.Fatalf("err %v, steps %+v; want %+v", err, *log, want)
	}
}

func TestAScopeThatWasAlreadyEngagedStillRecordsTheIncidentAndSaysSo(t *testing.T) { // CAP_BRAKE-03
	b, log := world()
	b.engaged["syn.cap.a"] = true
	if err := tripwire.Act(context.Background(), b, b, []tripwire.Firing{{RuleID: "rule_a", Scope: capScope("syn.cap.a")}}); err != nil {
		t.Fatal(err)
	}
	if len(*log) != 2 || !(*log)[1].already || (*log)[1].op != "incident" {
		t.Fatalf("steps %+v; want the incident to carry already-engaged", *log)
	}
}

func TestAnEngageThatFailsIsNotAnIncidentAndDoesNotStopTheOthers(t *testing.T) { // INV-03: the safe direction is to keep engaging
	b, log := world()
	boom := errors.New("boom")
	b.failOn["syn.cap.a"] = boom
	err := tripwire.Act(context.Background(), b, b, []tripwire.Firing{{RuleID: "rule_a", Scope: capScope("syn.cap.a")}, {RuleID: "rule_b", Scope: capScope("syn.cap.b")}})
	if !errors.Is(err, boom) {
		t.Fatalf("err %v; want the engage failure returned", err)
	}
	want := []step{{op: "engage-failed", kind: "CAPABILITY", key: "syn.cap.a"}, {op: "engage", kind: "CAPABILITY", key: "syn.cap.b"}, {op: "incident", rule: "rule_b", kind: "CAPABILITY", key: "syn.cap.b"}}
	if !reflect.DeepEqual(*log, want) {
		t.Fatalf("steps %+v; want %+v", *log, want)
	}
}

func TestARecordThatFailsIsReturnedAndNeverUndoesTheEngage(t *testing.T) { // INV-03
	b, _ := world()
	b.recErr = errors.New("record down")
	err := tripwire.Act(context.Background(), b, b, []tripwire.Firing{{RuleID: "rule_a", Scope: capScope("syn.cap.a")}})
	if !errors.Is(err, b.recErr) || !b.engaged["syn.cap.a"] {
		t.Fatalf("err %v, engaged %v; want the record failure and the scope still engaged", err, b.engaged)
	}
}

func TestNoFiringDoesNothingAndAnEngagerHasNoWayToClear(t *testing.T) { // INV-03
	b, log := world()
	if err := tripwire.Act(context.Background(), b, b, nil); err != nil || len(*log) != 0 {
		t.Fatalf("err %v, steps %+v; want nothing", err, *log)
	}
	if n := reflect.TypeOf((*tripwire.Engager)(nil)).Elem().NumMethod(); n != 1 {
		t.Errorf("Engager has %d methods; want exactly Engage", n)
	}
}
