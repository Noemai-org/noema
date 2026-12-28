package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type plainFacts struct{ err error }

func (p plainFacts) Facts(context.Context, explanation.Subject, string) (contracts.ExplanationFactsV3, error) {
	return contracts.ExplanationFactsV3{Classification: "SYNTH_PLAIN"}, p.err
}

type factsWithVerdict struct{ plainFacts }

func (f factsWithVerdict) FactsAndVerdicts(context.Context, explanation.Subject, string) (contracts.ExplanationFactsV3, []contracts.EnumsV1Verdict, error) {
	return contracts.ExplanationFactsV3{Classification: "SYNTH_VERDICT"}, []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED}, f.err
}

// A1957, INV-04: the router gives the verdicts of the source that owns the outcome, and none for a source that gives none.
func TestRES03TheRouterGivesTheVerdictsOfTheSourceThatOwnsTheOutcome(t *testing.T) {
	not := factsWithVerdict{plainFacts{rowreader.ErrOtherOutcome}}
	sub := explanation.Subject{TenantID: "ten_aa", PrincipalID: "usr_synthetic"}
	f, vs, err := routedFacts{not, factsWithVerdict{}}.FactsAndVerdicts(context.Background(), sub, "dec_01")
	if err != nil || f.Classification != "SYNTH_VERDICT" || len(vs) != 1 {
		t.Errorf("the owner: %+v, %v, %v", f, vs, err)
	}
	f, vs, err = routedFacts{not, plainFacts{}}.FactsAndVerdicts(context.Background(), sub, "dec_01")
	if err != nil || f.Classification != "SYNTH_PLAIN" || len(vs) != 0 {
		t.Errorf("an owner with no verdict: %+v, %v, %v", f, vs, err)
	}
	if _, vs, err = (routedFacts{not}).FactsAndVerdicts(context.Background(), sub, "dec_01"); vs != nil || !errors.Is(err, rowreader.ErrOtherOutcome) {
		t.Errorf("no owner: %v, %v", vs, err)
	}
}

// A1957, AGENT-13: an explanation recorded without its structured answer is named in the log by a fixed code, with no text.
func TestRES03AnExplanationWithoutAnAnswerIsLoggedByItsCodeAlone(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	logNoAnswer(explanation.Explanation{Text: "private words"})
	if buf.Len() != 0 {
		t.Errorf("logged with nothing missing: %s", buf.String())
	}
	logNoAnswer(explanation.Explanation{Text: "private words", NoAnswer: explanation.NoAnswerNextStep})
	if out := buf.String(); !strings.Contains(out, explanation.NoAnswerNextStep) || strings.Contains(out, "private") {
		t.Errorf("log %s", out)
	}
}
