package orchestrator_test

// A1650, A1655 (the Founder's approval of the one added arrow): a Trust REJECT whose reason the pack declares explainable takes EVALUATING to EXPLAINING, then to REJECTED with the
// explanation, or to EXPLAINING_BLOCKED when the validator blocks it. Every other REJECT still takes EVALUATING to REJECTED with no explanation. Trust's decision is never changed. The
// ports are test doubles of services built elsewhere; every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// askingFakes is a fakes that can also be asked whether a REJECT is explainable.
type askingFakes struct {
	*fakes
	yes   bool
	askEr error
}

func (a *askingFakes) ExplainsReject(_ context.Context, _ orchestrator.Session, _ string) (bool, error) {
	a.calls = append(a.calls, "asks")
	return a.yes, a.askEr
}

func rejectRunner(t *testing.T, f *fakes, explainer orchestrator.Explainer) *orchestrator.Runner {
	t.Helper()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: f, Evidence: f, Trust: f, Explainer: explainer, Recorder: f, Admissions: f})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func rejected() *fakes {
	f := happy()
	f.decision = orchestrator.Decision{ID: "dec_BB22", Outcome: contracts.EnumsV1DecisionOutcomeREJECT}
	f.expl = orchestrator.Explanation{Text: "Here is what we can see."}
	return f
}

// REQ-STM-001, A1655: an explainable REJECT is explained, then REJECTED, with the text as the answer.
func TestAnExplainableRejectIsExplainedAndThenRejected(t *testing.T) {
	f := rejected()
	res, err := rejectRunner(t, f, &askingFakes{fakes: f, yes: true}).RunRead(context.Background(), sess, turn)
	want := []orchestrator.State{"INTERPRETING", "EVALUATING", "EXPLAINING", "REJECTED"}
	if err != nil || !reflect.DeepEqual(states(f.changes), want) || res.Investigation.State != "REJECTED" || res.Answer != "Here is what we can see." {
		t.Fatalf("states %v, %+v, answer %q, err %v; want %v and the text", states(f.changes), res.Investigation, res.Answer, err, want)
	}
}

// REQ-EXP-002, A1655: a blocked explanation of a REJECT ends in EXPLAINING_BLOCKED and shows no text.
func TestABlockedExplanationOfARejectEndsBlockedWithNoText(t *testing.T) {
	f := rejected()
	f.expl = orchestrator.Explanation{Blocked: true}
	res, err := rejectRunner(t, f, &askingFakes{fakes: f, yes: true}).RunRead(context.Background(), sess, turn)
	want := []orchestrator.State{"INTERPRETING", "EVALUATING", "EXPLAINING", "EXPLAINING_BLOCKED"}
	if err != nil || !reflect.DeepEqual(states(f.changes), want) || res.Answer != "" {
		t.Fatalf("states %v, answer %q, err %v; want %v and no text", states(f.changes), res.Answer, err, want)
	}
}

// A1655: a REJECT the pack does not declare explainable, and an Explainer that cannot be asked, end as before: EVALUATING to REJECTED, no explanation.
func TestARejectThePackDoesNotExplainIsRejectedUnexplained(t *testing.T) {
	for name, explainer := range map[string]func(f *fakes) orchestrator.Explainer{
		"the pack does not declare it":  func(f *fakes) orchestrator.Explainer { return &askingFakes{fakes: f} },
		"the explainer cannot be asked": func(f *fakes) orchestrator.Explainer { return f },
	} {
		f := rejected()
		res, err := rejectRunner(t, f, explainer(f)).RunRead(context.Background(), sess, turn)
		want := []orchestrator.State{"INTERPRETING", "EVALUATING", "REJECTED"}
		if err != nil || !reflect.DeepEqual(states(f.changes), want) || res.Answer != "" {
			t.Errorf("%s: states %v, answer %q, err %v; want %v and no text", name, states(f.changes), res.Answer, err, want)
		}
		for _, c := range f.calls {
			if c == "explain" {
				t.Errorf("%s: the explainer rendered a REJECT the pack does not declare explainable", name)
			}
		}
	}
}

// AGENT-20: an Explainer that fails when asked stops the run with an error; the REJECT is not guessed either way.
func TestAFailedAskAboutARejectStopsTheRun(t *testing.T) {
	f := rejected()
	_, err := rejectRunner(t, f, &askingFakes{fakes: f, askEr: errors.New("synthetic")}).RunRead(context.Background(), sess, turn)
	if err == nil {
		t.Fatal("a failed question about a REJECT did not stop the run")
	}
	if got := states(f.changes); got[len(got)-1] != "EVALUATING" {
		t.Errorf("states %v; the run moved on after the failed question", got)
	}
}

// A1967: a REJECT leaves its machine reasons in the result whether or not the pack holds a sentence for it, so a refusal with no text is never a silent one.
func TestARejectGivesItsReasonCodesWithAndWithoutAText(t *testing.T) {
	for name, explained := range map[string]bool{"explained": true, "not explained": false} {
		f := rejected()
		f.decision.ReasonCodes = []string{"NOT_AUTHORIZED"}
		res, err := rejectRunner(t, f, &askingFakes{fakes: f, yes: explained}).RunRead(context.Background(), sess, turn)
		if err != nil || (res.Answer != "") != explained || !reflect.DeepEqual(res.ReasonCodes, []string{"NOT_AUTHORIZED"}) {
			t.Errorf("%s: answer %q, reasons %v, err %v; want NOT_AUTHORIZED", name, res.Answer, res.ReasonCodes, err)
		}
	}
}
