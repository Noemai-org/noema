package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/workflows"
)

// everyPort sets each port of an activities value to a stand-in: a nil pointer of the bounded type that implements the port, found among the bounded ports themselves.
func everyPort(t *testing.T, acts any, standIns ...any) {
	t.Helper()
	v := reflect.ValueOf(acts).Elem()
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if !f.IsExported() || f.Type.Kind() != reflect.Interface {
			continue
		}
		for _, s := range standIns {
			if reflect.TypeOf(s).Implements(f.Type) {
				v.Field(i).Set(reflect.ValueOf(s))
			}
		}
		if v.Field(i).IsNil() {
			t.Fatalf("%s.%s has no bounded port here: a new port needs one, and a place in the bound", v.Type(), f.Name)
		}
	}
}

func portsKept(t *testing.T, bounded any) {
	t.Helper()
	v := reflect.ValueOf(bounded).Elem()
	for i := range v.NumField() {
		if f := v.Type().Field(i); f.IsExported() && f.Type.Kind() == reflect.Interface && v.Field(i).IsNil() {
			t.Errorf("the registered %s lost its port %s: its activity refuses every call", v.Type(), f.Name)
		}
	}
}

// AGENT-16, TRU-05 (US-08, US-20): the bound of the worker's activities passes on every port the composition set. A port it forgets is an activity that always fails, although every part has its tests:
// the second decision of a voided handoff was lost here, and only the rehearsal showed it.
func TestTheBoundOfTheActivitiesKeepsEveryPort(t *testing.T) {
	b := activityBound{&activityGate{drain: time.Second}, time.Second}
	acts := &workflows.EscalateActivities{}
	everyPort(t, acts, boundedExecutor{}, boundedReader{}, boundedIssuer{}, boundedEvidence{}, boundedVerifier{}, boundedEnds{}, boundedCreate{})
	portsKept(t, b.escalate(acts))
	lapse := &workflows.LapseActivities{}
	everyPort(t, lapse, boundedLapseReader{}, boundedLapseApplier{})
	portsKept(t, b.lapses(lapse))
}
