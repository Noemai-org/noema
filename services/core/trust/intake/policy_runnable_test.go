package intake

// A363 (DEC-2026-11-19-architect-rulings-a362-a376; REQ-TRU-004, REQ-RES-001; EC-E05; INV-03, INV-16): "T11 never evaluates a rule over a produced fact", and what is authorized is the
// capabilities of the steps that can run now, plus the intent's own. A person who asks for a case names the first step of a graph whose later steps need the case that step makes. All data is SYNTHETIC.

import (
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// The route's rule reads the case that the create will make, so its evaluation fails until there is one. It cannot run yet, so nobody asks for it, and the create is decided by its own rules.
func TestA363TheFirstEvaluationNeverAsksThePolicyAboutAStepThatCannotRunYet(t *testing.T) {
	f, p, ev := firstEval(t, &runFake{ids: []string{capCase}})
	p.failFor = map[string]bool{capRoute: true}
	res := ev.run(tctx(t), ev.policySteps())
	if res.Decision.Outcome() != decide.Allow || !slices.Equal(p.queried(), []string{capCase}) {
		t.Fatalf("%s %v, the policy was asked about %v; want ALLOW and only %s", res.Decision.Outcome(), codes13(res.Decision), p.queried(), capCase)
	}
	if len(f.planReq) != 1 || !slices.Equal(f.planReq[0].Capabilities, []string{capCase}) {
		t.Errorf("planned %+v, want the create alone", f.planReq)
	}
}

// EC-E05, one case: a case is already open for the payment, so nothing of the graph can run. The intent's own capability is still asked about, and the pack's rule refuses it. Nothing is planned.
func TestA363AnOpenCaseIsTheRefusalOfThePacksRuleAndNotAFailure(t *testing.T) {
	f, p, ev := firstEval(t, &runFake{})
	p.by[capCase], f.rec = verdict("open_case_exists", policy.Reject), RecordResult{DecisionID: "dec_synth0001"}
	p.failFor = map[string]bool{capRoute: true}
	res := ev.run(tctx(t), ev.policySteps())
	if res.Decision.Outcome() != decide.Reject || !slices.Contains(codes13(res.Decision), "fin.reason.open_case_exists_reject") {
		t.Fatalf("%s %v, want REJECT fin.reason.open_case_exists_reject", res.Decision.Outcome(), codes13(res.Decision))
	}
	if len(f.planReq) != 0 || !slices.Equal(p.queried(), []string{capCase}) {
		t.Errorf("planned %+v, asked about %v; want no plan and only %s", f.planReq, p.queried(), capCase)
	}
}

// Every capability a plan may use was asked about: what can run now is asked, and a refusal of any of them refuses the whole.
func TestA363EveryStepThatCanRunIsStillAskedAbout(t *testing.T) {
	f, p, ev := firstEval(t, &runFake{ids: []string{capCase, capRoute}})
	p.by[capRoute], f.rec = verdict("route", policy.Reject), RecordResult{DecisionID: "dec_synth0001"}
	res := ev.run(tctx(t), ev.policySteps())
	if res.Decision.Outcome() != decide.Reject || !slices.Equal(p.queried(), []string{capCase, capRoute}) || len(f.planReq) != 0 {
		t.Errorf("%s %v, asked about %v, planned %+v; want REJECT after both", res.Decision.Outcome(), codes13(res.Decision), p.queried(), f.planReq)
	}
}

// Nobody knows what can run: the evaluation fails closed at T11, and the policy is not asked about a guess.
func TestA363ARunnableErrorEndsTheEvaluationBeforeThePolicy(t *testing.T) {
	f, p, ev := firstEval(t, &runFake{ids: []string{capCase}, err: errors.New("injected: the runnable port failed")})
	res := ev.run(tctx(t), ev.policySteps())
	if res.Decision.Outcome() != decide.Unknown || len(p.queried()) != 0 || len(f.planReq) != 0 {
		t.Errorf("%s, asked about %v; want UNKNOWN with nothing asked", res.Decision.Outcome(), p.queried())
	}
}

// Without the port nobody can say what runs, so every authorized capability is asked about, as before.
func TestA363WithNoRunnablePortTheWholeAuthorizedSetIsAskedAbout(t *testing.T) {
	_, p, ev := firstEval(t, nil)
	if res := ev.run(tctx(t), ev.policySteps()); res.Decision.Outcome() != decide.Allow || !slices.Equal(p.queried(), []string{capCase, capRoute}) {
		t.Errorf("%s, asked about %v; want ALLOW after the whole set", res.Decision.Outcome(), p.queried())
	}
}

// The intent's own capability is asked about also when only another step can run: a person who asks for one thing is never answered by the rules of another alone.
func TestA363TheIntentsOwnCapabilityIsAskedAboutBesideWhatCanRun(t *testing.T) {
	_, p, ev := firstEval(t, &runFake{ids: []string{capRoute}})
	ev.run(tctx(t), ev.policySteps())
	if !slices.Equal(p.queried(), []string{capCase, capRoute}) {
		t.Errorf("asked about %v; want the intent's own %s too", p.queried(), capCase)
	}
}

// A later step is judged after the one before it was verified, so nothing is left out of its question: what can run "now" is a question of a first evaluation only.
func TestA363ALaterStepAsksAboutAllOfItsCapabilities(t *testing.T) {
	r := &runFake{ids: []string{capCase}}
	_, _, ev := firstEval(t, r)
	ev.step = &stepScope{}
	if got, err := ev.askedCapabilities(tctx(t), []string{capCase, capRoute}); err != nil || !slices.Equal(got, []string{capCase, capRoute}) {
		t.Errorf("asks about %v, %v; want both", got, err)
	}
}
