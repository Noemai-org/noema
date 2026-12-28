package main

// EXP-01 (REQ-AUD-002, REQ-SEC-004; SoT 38.3; AGENT-13): the composed facts source says which resource a decision's facts are about, and an answer whose resource the Record does not name leaves a
// fixed code in the log. SYNTHETIC.

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

type subjectSource struct {
	explanation.FactsSource
	ref string
}

func (s subjectSource) SubjectOf(context.Context, explanation.Subject, string) (string, error) {
	return s.ref, nil
}

func TestTheRoutedFactsAskTheConfiguredPacksSourceForTheSubject(t *testing.T) {
	sub := explanation.Subject{TenantID: confTenant, PrincipalID: us18User}
	if got, err := (routedFacts{subjectSource{ref: "syn.thing:TX1"}, subjectSource{ref: "syn.thing:TX2"}}).SubjectOf(t.Context(), sub, "dec_AA1"); err != nil || got != "syn.thing:TX1" {
		t.Errorf("%q, %v", got, err)
	}
	for name, r := range map[string]routedFacts{"no source": nil, "a source that cannot say": {routedFacts(nil).plain()}} {
		if got, err := r.SubjectOf(t.Context(), sub, "dec_AA1"); err == nil || got != "" {
			t.Errorf("%s: %q, %v; want an error, never a silent nothing", name, got, err)
		}
	}
}

// plain is a source with no face but the first.
func (r routedFacts) plain() explanation.FactsSource { return struct{ explanation.FactsSource }{r} }

func TestAnAnswerWhoseResourceIsNotNamedIsLoggedByItsCodeOnly(t *testing.T) {
	var buf bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	logNotNamed(explanation.Explanation{Text: "private words"})
	if buf.Len() != 0 {
		t.Errorf("logged %q for an answer that named its resource", buf.String())
	}
	logNotNamed(explanation.Explanation{Text: "private words", NotNamed: explanation.NotNamedUnknown})
	if out := buf.String(); !strings.Contains(out, explanation.NotNamedUnknown) || strings.Contains(out, "private") {
		t.Errorf("logged %q; want the code and no words", out)
	}
}
