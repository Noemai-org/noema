package explanation_test

// OUT-04, A2157 (REQ-EXP-003, REQ-AUD-001; INV-13): the event of a refusal makes no claim when, and only when, the source shows a REJECT for which nothing was read and the template has no slot. Every
// other text keeps its claim, and the words a person gets never change. SYNTHETIC texts.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// unreadFacts is a source that says whether the decision is a refusal for which nothing was read.
type unreadFacts struct {
	fakeFacts
	yes   bool
	err   error
	asked []call
}

func (u *unreadFacts) RefusedUnread(_ context.Context, s explanation.Subject, id string) (bool, error) {
	u.asked = append(u.asked, call{s, id})
	return u.yes, u.err
}

func explainUnread(t *testing.T, tpl explanation.Templates, src explanation.FactsSource) (explanation.Explanation, explanation.Event) {
	t.Helper()
	rec := &fakeRecorder{}
	e, err := explanation.NewExplainer(explanation.Config{Templates: tpl, Forbidden: forbid, Facts: src, Recorder: rec, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Explain(context.Background(), subject, "dec_01J9X3")
	if err != nil || len(rec.events) != 1 {
		t.Fatalf("%+v, %v, events %+v", got, err, rec.events)
	}
	return got, rec.events[0]
}

func TestOUT04OnlyAnUnreadRefusalWithNoSlotMakesNoClaim(t *testing.T) {
	const bare, slot = "This service cannot do that.", "Your transfer of {fact:syn.amount} has settled."
	down := errors.New("synthetic: private words of a driver")
	for name, c := range map[string]struct {
		text, shown, refusalOf, kept string
		facts                        contracts.ExplanationFactsV3
		yes                          bool
		err                          error
	}{
		"an unread refusal":                 {text: bare, shown: bare, facts: withFacts(), yes: true, refusalOf: "dec_01J9X3"},
		"not shown to be one":               {text: bare, shown: bare, facts: withFacts()},
		"a template with a slot":            {text: slot, shown: "Your transfer of XTA 5,000 has settled.", facts: withFacts(fact("f1", "syn.amount", known, "XTA 5,000")), yes: true},
		"the source fails":                  {text: bare, shown: bare, facts: withFacts(), err: down, kept: explanation.KeptReadsUnknown},
		"the source fails and says yes too": {text: bare, shown: bare, facts: withFacts(), yes: true, err: down, kept: explanation.KeptReadsUnknown},
	} {
		src := &unreadFacts{fakeFacts: fakeFacts{f: c.facts}, yes: c.yes, err: c.err}
		got, ev := explainUnread(t, slotTemplates(t, c.text), src)
		if got.Text != c.shown || ev.Text != c.shown || ev.RefusalOf != c.refusalOf || got.KeptClaim != c.kept {
			t.Errorf("%s: shown %q, event %+v, kept %q; want %q, refusal of %q, kept %q", name, got.Text, ev, got.KeptClaim, c.shown, c.refusalOf, c.kept)
		}
		for _, a := range src.asked {
			if a.s != subject || a.decisionID != "dec_01J9X3" {
				t.Errorf("%s: asked about %+v", name, a)
			}
		}
	}
	// A source that cannot say shows nothing.
	if got, ev := explainUnread(t, slotTemplates(t, bare), &fakeFacts{f: withFacts()}); got.Text != bare || ev.RefusalOf != "" || got.KeptClaim != "" {
		t.Errorf("a source without the face: %+v, %+v", got, ev)
	}
}

// Advice is a text of its own with a claim of its own, so an answer that has one is never the form with no claim. A blocked text has no decision either.
func TestOUT04AnAnswerWithAdviceOrABlockedOneKeepsItsForm(t *testing.T) {
	src := &unreadFacts{fakeFacts: fakeFacts{f: advFacts("SYN_ADVICE")}, yes: true}
	tpl := partTemplates(t, map[string]string{advKey: advSummary, advKey + "/advice_do_not": advText}).WithMaskingLimits(packMaskingLimits(t))
	if _, ev := explainUnread(t, tpl, src); ev.Advice == nil || ev.RefusalOf != "" {
		t.Errorf("with advice: %+v", ev)
	}
	blocked := &unreadFacts{fakeFacts: fakeFacts{f: withFacts()}, yes: true}
	if got, ev := explainUnread(t, slotTemplates(t, "We guarantee it."), blocked); !got.Blocked || ev.Rendered || ev.RefusalOf != "" {
		t.Errorf("blocked: %+v, %+v", got, ev)
	}
}
