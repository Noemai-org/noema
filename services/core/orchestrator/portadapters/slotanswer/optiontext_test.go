package slotanswer_test

// AMB-03 (REQ-AMB-005, US-02; INV-02, INV-06, INV-12): the option a person's own words name. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/understanding"
)

type labels struct {
	asked   string
	version int
	offered []string
	gone    bool
	err     error
}

func (l *labels) Described(_ context.Context, s understanding.Session, intentID string, version int, slot string, offered []string) ([]decide.Described, []string, bool, error) {
	l.asked, l.version, l.offered = s.TenantID+"|"+s.PrincipalID+"|"+intentID+"|"+slot, version, offered
	if l.err != nil || l.gone {
		return nil, nil, false, l.err
	}
	return []decide.Described{{ID: "cand_a", Labels: []string{"on Monday at Yaba"}}, {ID: "cand_b", Labels: []string{"on Friday at Ikeja"}}}, []string{"the", "one"}, true, nil
}

func TestAMB03WordsGiveTheOptionThatStandsForTheirCandidate(t *testing.T) {
	r, l := newOptRig(t), &labels{}
	h := r.handler(t)
	h.Labels = l
	id, ok, err := h.Match(ctx(t), session, "clr_01ABC", "the Ikeja one")
	if id != "opt_2" || !ok || err != nil {
		t.Fatalf("%q %v %v; want opt_2", id, ok, err)
	}
	if l.asked != "ten_demo|"+session.PrincipalID+"|int_01J9X3|transaction" || l.version != 1 || !slices.Equal(l.offered, []string{"cand_a", "cand_b"}) {
		t.Errorf("read %+v; want the candidates the Record offered, as the session, for the version the question was about", l)
	}
	if strings.Contains(strings.Join(r.calls, "|"), "save") || strings.Contains(strings.Join(r.calls, "|"), "reevaluate") {
		t.Errorf("a match wrote something: %v", r.calls)
	}
	if id, ok, err := h.Match(ctx(t), session, "clr_01ABC", "the other one"); id != "" || ok || err != nil {
		t.Errorf("no match: %q %v %v", id, ok, err)
	}
	l.gone = true
	if id, ok, err := h.Match(ctx(t), session, "clr_01ABC", "the Ikeja one"); id != "" || ok || err != nil {
		t.Errorf("an offered candidate is gone: %q %v %v", id, ok, err)
	}
	h.Labels = nil
	if id, ok, err := h.Match(ctx(t), session, "clr_01ABC", "the Ikeja one"); id != "" || ok || err != nil {
		t.Errorf("no labels: %q %v %v", id, ok, err)
	}
}

func TestAMB03WordsForNoQuestionOfTheirsOrAFailedReadGiveNoOption(t *testing.T) {
	for name, c := range map[string]struct {
		mut  func(*optRig, *labels)
		want error
	}{
		"another person's":      {func(r *optRig, _ *labels) { r.prior.Intent = otherPrincipal(t) }, slotanswer.ErrNotFound},
		"a question by a slot":  {func(r *optRig, _ *labels) { r.ask.Mode = "SLOT" }, slotanswer.ErrNotOptionQuestion},
		"the set":               {func(r *optRig, _ *labels) { r.setErr = errSynthetic }, errSynthetic},
		"the candidates":        {func(_ *optRig, l *labels) { l.err = errSynthetic }, errSynthetic},
		"a set of another size": {func(r *optRig, _ *labels) { r.set.Offered = r.set.Offered[:1] }, slotanswer.ErrRecordedSet},
	} {
		r, l := newOptRig(t), &labels{}
		c.mut(r, l)
		h := r.handler(t)
		h.Labels = l
		if id, ok, err := h.Match(ctx(t), session, "clr_01ABC", "the Ikeja one"); id != "" || ok || !errors.Is(err, c.want) {
			t.Errorf("%s: %q %v %v; want %v", name, id, ok, err, c.want)
		}
	}
}

// REQ-INT-004, INV-06: words about a question whose intent went on by another answer name no option any more, and no candidate is read for them; after its own answer they are compared as they were asked.
func TestAMB03WordsAreComparedOnlyWithTheVersionTheirQuestionWasAbout(t *testing.T) {
	for by, want := range map[string]string{"clr_02XYZ": "", "": "", "clr_01ABC": "opt_2"} {
		r, l := newOptRig(t), &labels{}
		r.ask.IntentHash, r.prior.AnsweredBy = "sha256:"+strings.Repeat("0", 64), by
		h := r.handler(t)
		h.Labels = l
		id, ok, err := h.Match(ctx(t), session, "clr_01ABC", "the Ikeja one")
		if id != want || ok != (want != "") || err != nil || (l.asked != "") != ok || (ok && l.version != 0) {
			t.Errorf("answered by %q: %q %v %v, read %+v; want %q of the version before", by, id, ok, err, l, want)
		}
	}
}
