package orchestrator_test

// A1974 (REQ-RES-003; INV-04, INV-07): the handoff comes first and stands whatever happens to the text; the state stays ESCALATING, because a text is not a delivered handoff.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

type tellingFakes struct {
	*fakes
	yes   bool
	askEr error
}

func (a *tellingFakes) ExplainsHandoff(context.Context, orchestrator.Session, string) (bool, error) {
	a.calls = append(a.calls, "asks")
	return a.yes, a.askEr
}

type startedOnce struct {
	n   int
	err error
}

func (s *startedOnce) Start(context.Context, orchestrator.Session, orchestrator.EscalationRequest) error {
	s.n++
	return s.err
}

type aQueue struct{}

func (aQueue) QueueFor(context.Context, orchestrator.Session, string) (string, error) {
	return "SYNTH_QUEUE", nil
}

func TestRESAHandoffOnAnUnclearStateTellsWhatIsKnownAndNeverDependsOnTheText(t *testing.T) {
	askFails, startFails := errors.New("synthetic: no rows"), errors.New("synthetic: no workflow")
	for name, c := range map[string]struct {
		yes, blocked   bool
		ask, start     error
		explain        error
		answer         string
		wantAsk, wantS bool
	}{
		"an unclear state":            {yes: true, answer: "What we know."},
		"another handoff":             {},
		"a text that may not be told": {yes: true, blocked: true},
		"the question fails":          {ask: askFails, wantAsk: true},
		"the text fails":              {yes: true, explain: askFails, wantAsk: true},
		"the handoff fails":           {yes: true, start: startFails, answer: "What we know.", wantS: true},
		"both fail":                   {ask: askFails, start: startFails, wantAsk: true, wantS: true},
	} {
		f := happy()
		f.decision = orchestrator.Decision{ID: "dec_BB22", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: f.interp.IntentRef}
		f.expl, f.explEr = orchestrator.Explanation{Text: "What we know."}, c.explain
		if c.blocked {
			f.expl = orchestrator.Explanation{Blocked: true}
		}
		esc := &startedOnce{err: c.start}
		r := rejectRunner(t, f, &tellingFakes{fakes: f, yes: c.yes, askEr: c.ask}).WithEscalation(esc).WithEscalationQueues(aQueue{})
		res, err := r.RunRead(context.Background(), sess, turn)
		if res.Investigation.State != "ESCALATING" || res.Answer != c.answer || esc.n != 1 {
			t.Errorf("%s: %s, answer %q, %d handoffs", name, res.Investigation.State, res.Answer, esc.n)
		}
		if errors.Is(err, askFails) != c.wantAsk || errors.Is(err, startFails) != c.wantS || (!c.wantAsk && !c.wantS && err != nil) {
			t.Errorf("%s: error %v", name, err)
		}
	}
}
