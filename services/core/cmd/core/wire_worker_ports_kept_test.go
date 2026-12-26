package main

import (
	"errors"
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
	b := activityBound{mustGate(t, time.Second), time.Second}
	acts := &workflows.EscalateActivities{}
	everyPort(t, acts, boundedExecutor{}, boundedReader{}, boundedIssuer{}, boundedEvidence{}, boundedVerifier{}, boundedEnds{}, boundedCreate{})
	portsKept(t, b.handoff(acts))
	lapse := &workflows.LapseActivities{}
	everyPort(t, lapse, boundedLapseReader{}, boundedLapseApplier{})
	portsKept(t, b.lapses(lapse))
}

// REQ-EXE-006, INV-07 (EXE-19): every port the worker registers goes through the one bound, so a drain that gave up ends them all: with the gate over and shut, no port's call reaches the part behind it.
func TestAShutGateStopsEveryPortOfEveryActivity(t *testing.T) {
	g := mustGate(t, time.Millisecond)
	if _, err := g.enter(); err != nil {
		t.Fatal(err)
	}
	if err := g.shut(); !errors.Is(err, ErrWorkerDrainTimeout) {
		t.Fatalf("shut: %v", err)
	}
	b := activityBound{g, time.Second}
	acts, lapse := &workflows.EscalateActivities{}, &workflows.LapseActivities{}
	everyPort(t, acts, boundedExecutor{}, boundedReader{}, boundedIssuer{}, boundedEvidence{}, boundedVerifier{}, boundedEnds{}, boundedCreate{})
	everyPort(t, lapse, boundedLapseReader{}, boundedLapseApplier{})
	called := 0
	for _, bounded := range []any{b.handoff(acts), b.lapses(lapse)} {
		v := reflect.ValueOf(bounded).Elem()
		for i := range v.NumField() {
			f := v.Field(i)
			if f.Kind() != reflect.Interface || f.IsNil() {
				continue
			}
			for m := range f.Type().NumMethod() { // the port's own methods; the part behind it is empty, so a call that got through would panic
				method := f.Elem().MethodByName(f.Type().Method(m).Name)
				in := []reflect.Value{reflect.ValueOf(t.Context())}
				for a := 1; a < method.Type().NumIn(); a++ {
					in = append(in, reflect.Zero(method.Type().In(a)))
				}
				out := method.Call(in)
				if err, _ := out[len(out)-1].Interface().(error); !errors.Is(err, ErrWorkerStopping) {
					t.Errorf("%s.%s after the drain: %v; want ErrWorkerStopping", v.Type().Field(i).Name, f.Type().Method(m).Name, err)
				}
				called++
			}
		}
	}
	if called < 9 {
		t.Errorf("%d port methods were called; want at least one for each of the nine ports", called)
	}
}
