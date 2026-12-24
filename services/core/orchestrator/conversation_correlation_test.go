package orchestrator_test

// REQ-AUD-004, REQ-CTX-007: a run is a workflow activity, whose context has no edge chain, yet the readers a port uses (the injection screen of a stored payload) refuse a read that has no
// correlation. The run puts the turn's own correlation in the context every port is called with (found by the G1 stack run, A1248). SYNTHETIC.

import (
	"context"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

type corrSeen struct {
	*fakes
	got map[string]string
}

func (s *corrSeen) note(name string, ctx context.Context) {
	s.got[name] = telemetry.CorrelationFrom(ctx)
}

func (s *corrSeen) Interpret(ctx context.Context, se orchestrator.Session, t orchestrator.Turn) (orchestrator.Interpretation, error) {
	s.note("interpret", ctx)
	return s.fakes.Interpret(ctx, se, t)
}

func (s *corrSeen) Read(ctx context.Context, se orchestrator.Session, ref string) (orchestrator.EvidenceRef, error) {
	s.note("evidence", ctx)
	return s.fakes.Read(ctx, se, ref)
}

func (s *corrSeen) Decide(ctx context.Context, se orchestrator.Session, ref string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	s.note("decide", ctx)
	return s.fakes.Decide(ctx, se, ref, e)
}

func (s *corrSeen) Explain(ctx context.Context, se orchestrator.Session, id string) (orchestrator.Explanation, error) {
	s.note("explain", ctx)
	return s.fakes.Explain(ctx, se, id)
}

func TestEveryPortOfARunIsCalledUnderTheTurnsCorrelation(t *testing.T) {
	f := happy()
	s := &corrSeen{fakes: f, got: map[string]string{}}
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: s, Evidence: s, Trust: s, Explainer: s, Recorder: f, Admissions: f})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RunRead(context.Background(), sess, turn); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"interpret", "evidence", "decide", "explain"} {
		if s.got[name] != turn.CorrelationID {
			t.Errorf("%s was called under correlation %q, want the turn's %q", name, s.got[name], turn.CorrelationID)
		}
	}
}

type wcorrSeen struct {
	*wfakes
	got map[string]string
}

func (s *wcorrSeen) Interpret(ctx context.Context, se orchestrator.Session, t orchestrator.Turn) (orchestrator.Interpretation, error) {
	s.got["interpret"] = telemetry.CorrelationFrom(ctx)
	return s.wfakes.Interpret(ctx, se, t)
}

func (s *wcorrSeen) Read(ctx context.Context, se orchestrator.Session, ref string) (orchestrator.EvidenceRef, error) {
	s.got["evidence"] = telemetry.CorrelationFrom(ctx)
	return s.wfakes.Read(ctx, se, ref)
}

func (s *wcorrSeen) Decide(ctx context.Context, se orchestrator.Session, ref string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	s.got["decide"] = telemetry.CorrelationFrom(ctx)
	s.got["decide_turn"] = orchestrator.TurnIDFrom(ctx)
	return s.wfakes.Decide(ctx, se, ref, e)
}

// The live runner is the WriteRunner (a read takes its read arrows), so it carries the same correlation (found by the G1 stack run, A1248).
func TestEveryPortOfAWriteRunnersRunIsCalledUnderTheTurnsCorrelation(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{{ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, Read: true, IntentRef: "int_AA11"}}
	s := &wcorrSeen{wfakes: w, got: map[string]string{}}
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab},
		orchestrator.Ports{Interpreter: s, Evidence: s, Trust: s, Explainer: w.fakes, Recorder: w.fakes, Admissions: w.fakes},
		orchestrator.WritePorts{Executor: w, Verifier: w, Journal: w, Bindings: w}, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RunWrite(context.Background(), sess, turn); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"interpret", "evidence", "decide"} {
		if s.got[name] != turn.CorrelationID {
			t.Errorf("%s was called under correlation %q, want the turn's %q", name, s.got[name], turn.CorrelationID)
		}
	}
	// A1254: Trust keys an ESCALATE reached before the policy was evaluated by the client's request ID of the turn (A581, PERD EC-E16), so the turn's own request ID rides the context too.
	if s.got["decide_turn"] != turn.RequestID {
		t.Errorf("decide was called with turn id %q, want the turn's request ID %q", s.got["decide_turn"], turn.RequestID)
	}
}
