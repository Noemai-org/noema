package intake

// TRU-06 (REQ-TRU-006, REQ-AUD-001; PERD 23.5; A640, A660, A694; INV-16, INV-21, EC-T05): T12 derives the routing of every clock it evaluated from the pack's priority routing and the decision
// carries the evaluations to the Recorder. A priority is raised and never lowered. Every clock, queue and value is SYNTHETIC.

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// priorityTable is a pack's priority routing as a test writes it.
type priorityTable map[string]clocks.Entry

func (p priorityTable) Lookup(phase string) (clocks.Entry, bool) { e, ok := p[phase]; return e, ok }

var syntheticPriorities = priorityTable{
	"NOT_STARTED": {Priority: clocks.PriorityLow, OwnerQueue: "QUEUE_IDLE"}, "RUNNING": {Priority: clocks.PriorityNormal, OwnerQueue: "QUEUE_RUN"},
	"AT_RISK": {Priority: clocks.PriorityHigh, OwnerQueue: "QUEUE_RISK"}, "BREACHED": {Priority: clocks.PriorityHigh, OwnerQueue: "QUEUE_LATE"},
}

type slaSeen struct {
	clock    string
	phase    clocks.Phase
	priority clocks.Priority
	queue    string
	raised   bool
}

func slaOf(evs []clocks.Evaluation) []slaSeen {
	var out []slaSeen
	for _, e := range evs {
		out = append(out, slaSeen{string(e.Status.ClockID), e.Status.Phase, e.Priority, e.OwnerQueue, e.Raised})
	}
	return out
}

func TestT12KeepsTheRoutingOfEveryClockAndNeverLowersThePriority(t *testing.T) { // EC-T05: "Priority recomputed; route at higher priority", never a downgrade
	for name, c := range map[string]struct {
		clocks []ClockInstance
		want   []slaSeen
	}{
		"a clock that crossed its boundary": {[]ClockInstance{clockAt("syn.clock.late", 0)}, []slaSeen{{"syn.clock.late", clocks.Breached, clocks.PriorityHigh, "QUEUE_LATE", false}}},
		"a later clock raises it": {[]ClockInstance{clockAt("syn.clock.run", 600), clockAt("syn.clock.late", 0)},
			[]slaSeen{{"syn.clock.run", clocks.Running, clocks.PriorityNormal, "QUEUE_RUN", false}, {"syn.clock.late", clocks.Breached, clocks.PriorityHigh, "QUEUE_LATE", true}}},
		"a later clock never lowers it": {[]ClockInstance{clockAt("syn.clock.late", 0), {Clock: syntheticClock("syn.clock.idle", clockSeconds)}},
			[]slaSeen{{"syn.clock.late", clocks.Breached, clocks.PriorityHigh, "QUEUE_LATE", false}, {"syn.clock.idle", clocks.NotStarted, clocks.PriorityHigh, "QUEUE_IDLE", false}}},
	} {
		ev := newEv(t, &fake{set: ClockSet{AtRisk: quarterOf, Clocks: c.clocks}})
		run(t, ev, decide.T12Clocks)
		if got := slaOf(ev.requestForRecord().SLAEvaluations); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: the Record request carries %+v, want %+v", name, got, c.want)
		}
	}
}

func TestT12WithoutAUsablePriorityRoutingIsUnknownAndAsksNoRouting(t *testing.T) { // A660, INV-16: no default priority, and no clock acted on without its event
	set := ClockSet{AtRisk: quarterOf, Clocks: []ClockInstance{clockAt("syn.clock.late", 0)}}
	for name, f := range map[string]*fake{
		"no routing":           {set: set, noPriorities: true},
		"an unlisted phase":    {set: ClockSet{AtRisk: quarterOf, Clocks: set.Clocks, Priorities: priorityTable{"RUNNING": syntheticPriorities["RUNNING"]}}},
		"an unknown priority":  {set: ClockSet{AtRisk: quarterOf, Clocks: set.Clocks, Priorities: priorityTable{"BREACHED": {Priority: "URGENT", OwnerQueue: "QUEUE_LATE"}}}},
		"a queue off its form": {set: ClockSet{AtRisk: quarterOf, Clocks: set.Clocks, Priorities: priorityTable{"BREACHED": {Priority: clocks.PriorityHigh, OwnerQueue: "a queue"}}}},
	} {
		ev := newEv(t, f)
		d, trace := run(t, ev, decide.T12Clocks)
		failedClosed(t, name, d, trace, decide.T12Clocks)
		if f.called("Route") || len(ev.requestForRecord().SLAEvaluations) != 0 {
			t.Errorf("%s: the routing was asked or an evaluation was kept", name)
		}
	}
}

func TestT12WithNoClockNeedsNoPriorityRoutingAndKeepsNothing(t *testing.T) {
	ev := newEv(t, &fake{set: ClockSet{AtRisk: quarterOf}, noPriorities: true})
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
	if got := slaOf(rec0(t, f).SLAEvaluations); len(got) != 1 || got[0].clock != "syn.clock.run" || got[0].priority != clocks.PriorityNormal {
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
