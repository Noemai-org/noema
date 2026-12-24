package intake

// TRU-06 (REQ-TRU-006, REQ-AUD-001; PERD 23.5; A1975; INV-16, INV-21, EC-T05): the decision carries every clock T12 evaluated to the Recorder, each with its own phase and nothing derived from it. Every
// clock and value is SYNTHETIC.

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type slaSeen struct {
	clock string
	phase clocks.Phase
}

func slaOf(sts []clocks.Status) []slaSeen {
	var out []slaSeen
	for _, s := range sts {
		out = append(out, slaSeen{string(s.ClockID), s.Phase})
	}
	return out
}

func TestT12KeepsEveryClockInOrderWithItsOwnPhase(t *testing.T) { // EC-T05: a clock that crossed its boundary is BREACHED at the decision; one clock never changes another's phase
	for name, c := range map[string]struct {
		clocks []ClockInstance
		want   []slaSeen
	}{
		"a clock that crossed its boundary": {[]ClockInstance{clockAt("syn.clock.late", 0)}, []slaSeen{{"syn.clock.late", clocks.Breached}}},
		"a running one before a breached one": {[]ClockInstance{clockAt("syn.clock.run", 600), clockAt("syn.clock.late", 0)},
			[]slaSeen{{"syn.clock.run", clocks.Running}, {"syn.clock.late", clocks.Breached}}},
		"a breached one before one not started": {[]ClockInstance{clockAt("syn.clock.late", 0), {Clock: syntheticClock("syn.clock.idle", clockSeconds)}},
			[]slaSeen{{"syn.clock.late", clocks.Breached}, {"syn.clock.idle", clocks.NotStarted}}},
	} {
		ev := newEv(t, &fake{set: ClockSet{AtRisk: quarterOf, Clocks: c.clocks}})
		run(t, ev, decide.T12Clocks)
		if got := slaOf(ev.requestForRecord().SLAEvaluations); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: the Record request carries %+v, want %+v", name, got, c.want)
		}
	}
}

func TestT12WithNoClockKeepsNothing(t *testing.T) {
	ev := newEv(t, &fake{set: ClockSet{AtRisk: quarterOf}})
	_, trace := run(t, ev, decide.T12Clocks)
	wentOn(t, "no clocks", trace, decide.T12Clocks)
	if got := ev.requestForRecord().SLAEvaluations; len(got) != 0 {
		t.Fatalf("the Record request carries %+v with no clock", got)
	}
}

func TestTheDecisionCarriesTheClocksOfItsEvaluationAndNoOthers(t *testing.T) { // REQ-AUD-001
	f := newFake13()
	ev := newEval13(t, f)
	ev.now = tNow // the fixture starts at T13 and has read no clock
	ev.svc.Ports.Clocks = &fake{set: ClockSet{AtRisk: quarterOf, Clocks: []ClockInstance{clockAt("syn.clock.run", 600)}}}
	run(t, ev, decide.T12Clocks)
	run13(t, ev)
	if got := slaOf(rec0(t, f).SLAEvaluations); len(got) != 1 || got[0].clock != "syn.clock.run" || got[0].phase != clocks.Running {
		t.Fatalf("the Record request carries %+v, want the one clock T12 evaluated", got)
	}
	g := newFake13()
	run13(t, newEval13(t, g))
	if got := rec0(t, g).SLAEvaluations; len(got) != 0 {
		t.Fatalf("the Record request carries %+v for a T12 that did not run", got)
	}
}

// requestForRecord is a Record request as the evaluation hands it to the Recorder.
func (e *evaluation) requestForRecord() RecordRequest {
	s := &recordSpy{}
	was := e.svc.Ports.Recorder
	e.svc.Ports.Recorder = s
	defer func() { e.svc.Ports.Recorder = was }()
	_, _ = e.record(context.Background(), RecordRequest{})
	return s.got
}

type recordSpy struct{ got RecordRequest }

func (s *recordSpy) Record(_ context.Context, r RecordRequest) (RecordResult, error) {
	s.got = r
	return RecordResult{}, nil
}
