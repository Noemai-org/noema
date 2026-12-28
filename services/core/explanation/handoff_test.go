package explanation_test

// A1974 (INV-12): whether a handoff is told is asked for one person's own recorded decision; without a person, a tenant or a decision id nothing is asked.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
)

type handoffFacts struct {
	fakeFacts
	yes   bool
	err   error
	asked int
}

func (h *handoffFacts) ExplainsHandoff(context.Context, explanation.Subject, string) (bool, error) {
	h.asked++
	return h.yes, h.err
}

func TestRESAHandoffIsAskedAboutForAPersonAndADecisionOnly(t *testing.T) {
	down := errors.New("synthetic: no rows")
	src := &handoffFacts{yes: true}
	build := func(f explanation.FactsSource) *explanation.Explainer {
		e, err := explanation.NewExplainer(explanation.Config{Templates: slotTemplates(t, "Your transfer has settled."), Forbidden: forbid, Facts: f, Recorder: &fakeRecorder{}, Timeout: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e, own := build(src), explanation.Subject{TenantID: "ten_aa", PrincipalID: "usr_synthetic"}
	for name, c := range map[string]struct {
		s    explanation.Subject
		id   string
		want error
	}{
		"no tenant":   {explanation.Subject{PrincipalID: own.PrincipalID}, "dec_AA11", explanation.ErrNoSubject},
		"no person":   {explanation.Subject{TenantID: own.TenantID}, "dec_AA11", explanation.ErrNoSubject},
		"no decision": {own, "", explanation.ErrBadDecision},
	} {
		if yes, err := e.ExplainsHandoff(context.Background(), c.s, c.id); yes || !errors.Is(err, c.want) || src.asked != 0 {
			t.Errorf("%s: %v, %v, asked %d", name, yes, err, src.asked)
		}
	}
	if yes, err := e.ExplainsHandoff(context.Background(), own, "dec_AA11"); !yes || err != nil {
		t.Errorf("its own: %v, %v", yes, err)
	}
	src.err = down
	if yes, err := e.ExplainsHandoff(context.Background(), own, "dec_AA11"); yes || !errors.Is(err, down) {
		t.Errorf("a failed read: %v, %v", yes, err)
	}
	if yes, err := build(&fakeFacts{}).ExplainsHandoff(context.Background(), own, "dec_AA11"); yes || err != nil {
		t.Errorf("a source that cannot say: %v, %v", yes, err)
	}
}
