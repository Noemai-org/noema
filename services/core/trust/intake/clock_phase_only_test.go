package intake

// TRU-06 (A1975, A1854; REQ-TRU-006, REQ-AUD-001; INV-14, INV-16, INV-21, EC-T05): T12 keeps the phase of every clock and derives nothing else from it. A clock needs no routing to a person, and Trust
// holds none. A clock that cannot be used still stops the evaluation. Every clock and value is SYNTHETIC.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// phaseOnlyClocks is a Clocks port that gives clocks and an at-risk fraction and nothing about who takes the matter.
type phaseOnlyClocks struct {
	set   []ClockInstance
	asked []clocks.Status
}

func (p *phaseOnlyClocks) Applicable(context.Context, ClockQuery) (ClockSet, error) {
	return ClockSet{AtRisk: quarterOf, Clocks: p.set}, nil
}

func (p *phaseOnlyClocks) Route(_ context.Context, _ ClockQuery, s []clocks.Status) (ClockRouting, error) {
	p.asked = s
	return ClockRouting{Escalate: true, ReasonCode: tPackCode}, nil
}

func TestAClockIsEvaluatedAndItsPhaseRoutedWithNoQueueOrPriority(t *testing.T) { // A1975, EC-T05: the clock crossed its boundary and the matter is escalated with the pack's reason
	p := &phaseOnlyClocks{set: []ClockInstance{clockAt("syn.clock.late", 0)}}
	ev := newEv(t, &fake{})
	ev.svc.Ports.Clocks = p
	d, trace := run(t, ev, decide.T12Clocks)
	stopped(t, "a breached clock and no table of queues", d, trace, decide.T12Clocks, decide.Escalate, []string{tPackCode}, escalateAtT12)
	if len(p.asked) != 1 || p.asked[0].Phase != clocks.Breached || ev.slaPhase != string(clocks.Breached) {
		t.Errorf("the pack was asked about %+v and the phase kept is %q, want the one breached clock", p.asked, ev.slaPhase)
	}
	if n := len(ev.requestForRecord().SLAEvaluations); n != 1 {
		t.Errorf("the Record request carries %d clocks, want 1", n)
	}
}

func TestAnUnusableClockStopsTheEvaluationAndRecordsNone(t *testing.T) { // INV-16, A1975: the gate fails closed; a clock jump back (an anchor after now) is one of them
	for name, c := range map[string]ClockInstance{
		"the clock jumped back": {Clock: syntheticClock("syn.clock.a", clockSeconds), Anchor: anchored(tNow + 1)},
		"no duration":           {Clock: syntheticClock("syn.clock.a", 0), Anchor: anchored(clockStart)},
		"no label":              func() ClockInstance { c := clockAt("syn.clock.a", 100); c.Clock.Label = ""; return c }(),
	} {
		p := &phaseOnlyClocks{set: []ClockInstance{clockAt("syn.clock.good", 600), c}}
		ev := newEv(t, &fake{})
		ev.svc.Ports.Clocks = p
		d, trace := run(t, ev, decide.T12Clocks)
		failedClosed(t, name, d, trace, decide.T12Clocks)
		if p.asked != nil || len(ev.requestForRecord().SLAEvaluations) != 0 {
			t.Errorf("%s: the routing was asked, or a clock was kept for the Record", name)
		}
	}
}

func TestTrustHoldsNoQueueAndNoPriority(t *testing.T) { // A1975, A1854, INV-14: the names cannot come back under Trust without this test failing
	banned := regexp.MustCompile(`PriorityLookup|Prioritise|OwnerQueue|owner_queue|priorityrouting|PriorityRouting|PriorityHigh|evaluatePriorities`)
	seen := 0
	err := filepath.WalkDir("..", func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		seen++
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if m := banned.Find(src); m != nil {
			t.Errorf("%s names %s", path, m)
		}
		return nil
	})
	if err != nil || seen < 50 {
		t.Fatalf("%d files read, %v: the test proves nothing", seen, err)
	}
}
