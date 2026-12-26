package trustport_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type failSpy struct{ evalSpy }

func (f *failSpy) EscalateFailed(ctx context.Context, r intake.Request) (intake.Result, error) {
	return f.Evaluate(ctx, r)
}

// A2315 (REQ-TRU-010; INV-03, INV-12; EC-E16): the request is the session's and the stored intent's, and only a recorded ESCALATE with no grant is an answer.
func TestA2315OnlyARecordedHandoffAnswersForAFailedEvaluation(t *testing.T) {
	const turn = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b50"
	stored := &intentsStub{a: intake.AdmittedIntent{CorrelationID: "cor_synth1"}}
	ask := func(e trustport.Evaluator, s orchestrator.Session) (orchestrator.Decision, error) {
		return trustport.Port{Evaluator: e, Intents: stored, Records: &recordsStub{}}.DecideFailed(orchestrator.WithTurnID(ctx(t), turn), s, "int_synth1@2")
	}
	escalate := decisionOf(t, decide.Escalate)
	good := &failSpy{evalSpy{res: intake.Result{Decision: escalate, DecisionID: "dec_1"}}}
	d, err := ask(good, sess)
	if err != nil || d.ID != "dec_1" || d.Outcome != "ESCALATE" || d.IntentRef != "int_synth1@2" || len(d.GrantIDs) != 0 {
		t.Fatalf("%+v, %v", d, err)
	}
	want := intake.Request{Session: intake.Session{TenantID: "ten_1", PrincipalID: "prn_1", Role: "customer"}, CorrelationID: "cor_synth1", IntentRef: "int_synth1@2", TurnID: turn}
	if len(good.got) != 1 || good.got[0] != want {
		t.Errorf("asked %+v, want %+v", good.got, want)
	}
	for name, res := range map[string]intake.Result{
		"not recorded": {Decision: escalate},
		"with a grant": {Decision: escalate, DecisionID: "dec_1", GrantIDs: []string{"grt_1"}},
		"a refusal":    {Decision: decisionOf(t, decide.Reject), DecisionID: "dec_1"},
		"an UNKNOWN":   {Decision: decisionOf(t, decide.Unknown), DecisionID: "dec_1"},
		"an ALLOW":     {Decision: decisionOf(t, decide.Allow), DecisionID: "dec_1"},
	} {
		if d, err := ask(&failSpy{evalSpy{res: res}}, sess); !errors.Is(err, trustport.ErrBadAnswer) || d.ID != "" {
			t.Errorf("%s: %+v, %v", name, d, err)
		}
	}
	if _, err := ask(good, orchestrator.Session{TenantID: "ten_1"}); !errors.Is(err, trustport.ErrSession) {
		t.Errorf("no principal: %v", err)
	}
	if _, err := ask(&evalSpy{}, sess); !errors.Is(err, trustport.ErrConfig) {
		t.Errorf("an evaluator with no such face: %v", err)
	}
}
