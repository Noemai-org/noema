package explanation_test

// EXP-01 (REQ-AUD-002, REQ-EXP-002, REQ-SEC-004; SoT 38.3): an answer that states facts names, in its Record event, the resource they are about, so that a disclosure of another person's resource can be
// found in the Record. An answer that states no fact names none. SYNTHETIC references and texts.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/answer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const synRef = "syn.thing:TX4411"

// aboutFacts is a source that says which resource the decision's facts are about.
type aboutFacts struct {
	fakeFacts
	ref   string
	err   error
	asked []call
}

func (a *aboutFacts) SubjectOf(_ context.Context, s explanation.Subject, id string) (string, error) {
	a.asked = append(a.asked, call{s, id})
	return a.ref, a.err
}

func explainAbout(t *testing.T, tpl explanation.Templates, src explanation.FactsSource) (explanation.Explanation, error, []explanation.Event) {
	t.Helper()
	rec := &fakeRecorder{}
	e, err := explanation.NewExplainer(explanation.Config{Templates: tpl, Forbidden: forbid, Facts: src, Recorder: rec, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Explain(context.Background(), subject, "dec_01J9X3")
	return got, err, rec.events
}

func TestAnAnswerNamesTheResourceItsFactsAreAbout(t *testing.T) {
	const bare, slot = "This service cannot do that.", "Your transfer of {fact:syn.amount} has settled."
	filled := withFacts(fact("f1", "syn.amount", known, "XTA 5,000"))
	for name, c := range map[string]struct {
		text, ref, names string
		facts            contracts.ExplanationFactsV3
	}{
		"a text with a fact":            {text: slot, ref: synRef, names: synRef, facts: filled},
		"a text with no fact":           {text: bare, ref: synRef, facts: withFacts()},
		"a fact about nothing resolved": {text: slot, facts: filled},
	} {
		src := &aboutFacts{fakeFacts: fakeFacts{f: c.facts}, ref: c.ref}
		got, err, events := explainAbout(t, slotTemplates(t, c.text), src)
		if err != nil || got.Blocked || got.Text == "" || len(events) != 1 {
			t.Fatalf("%s: %+v, %v, %+v; the person gets the answer", name, got, err, events)
		}
		if events[0].Discloses != c.names || got.NotNamed != "" {
			t.Errorf("%s: the event names %q with code %q; want %q and no code", name, events[0].Discloses, got.NotNamed, c.names)
		}
		for _, a := range src.asked {
			if a.s != subject || a.decisionID != "dec_01J9X3" {
				t.Errorf("%s: asked about %+v", name, a)
			}
		}
	}
}

// A fact that only the advice or a part of the structured answer states is told to the person too.
func TestAFactInTheAdviceIsADisclosureToo(t *testing.T) {
	f := withFacts(fact("f1", "syn.amount", known, "XTA 5,000"))
	f.OutcomeId, f.Classification, f.Advice = partOutcome, advClass, []string{"SYN_ADVICE"}
	tpl := partTemplates(t, map[string]string{advKey: advSummary, advKey + "/advice_do_not": "Do not send {fact:syn.amount} again."}).WithMaskingLimits(packMaskingLimits(t))
	got, err, events := explainAbout(t, tpl, &aboutFacts{fakeFacts: fakeFacts{f: f}, ref: synRef})
	if err != nil || got.Blocked || len(events) != 1 || events[0].Advice == nil {
		t.Fatalf("%+v, %v, %+v", got, err, events)
	}
	if events[0].Discloses != synRef {
		t.Errorf("the event names %q; want the resource of the advice's fact", events[0].Discloses)
	}
}

// When the rows cannot say which resource the facts are about, nothing is recorded and nothing is told: a disclosure that cannot be named is not made.
func TestAnAnswerWhoseResourceCannotBeReadIsNotTold(t *testing.T) {
	down := errors.New("synthetic: no store")
	src := &aboutFacts{fakeFacts: fakeFacts{f: withFacts(fact("f1", "syn.amount", known, "XTA 5,000"))}, err: down}
	got, err, events := explainAbout(t, slotTemplates(t, "Your transfer of {fact:syn.amount} has settled."), src)
	if !errors.Is(err, down) || got.Text != "" || len(events) != 0 {
		t.Errorf("%+v, %v, %+v; want the error, no text and no event", got, err, events)
	}
}

// A source that cannot say leaves its code: the Record then names no resource, and that is never read as "nothing was disclosed".
func TestASourceThatCannotNameTheResourceLeavesItsCode(t *testing.T) {
	got, err, events := explainAbout(t, slotTemplates(t, "Your transfer of {fact:syn.amount} has settled."), &fakeFacts{f: withFacts(fact("f1", "syn.amount", known, "XTA 5,000"))})
	if err != nil || len(events) != 1 || events[0].Discloses != "" || got.NotNamed != explanation.NotNamedUnknown {
		t.Errorf("%+v, %v, %+v", got, err, events)
	}
}

// A fact that only a part of the structured answer states is a disclosure, and such an answer is never the form with no claim: that form has no place for the reference. An answer that could not be made
// is not told, so its parts disclose nothing.
func TestAFactInAPartOfTheAnswerIsADisclosureToo(t *testing.T) {
	f := withFacts(fact("f1", "syn.amount", known, "XTA 5,000"))
	f.OutcomeId, f.Classification = partOutcome, advClass
	for name, c := range map[string]struct {
		found, next, ref string
	}{"a part with a fact": {"Found {fact:syn.amount}.", "We will look again.", synRef}, "no part with a fact": {"Found.", "We will look again.", ""}, "an answer that is not made": {"Found {fact:syn.amount}.", "We guarantee it.", ""}} {
		src := &subjectAndRefusal{aboutFacts: aboutFacts{fakeFacts: fakeFacts{f: f}, ref: synRef}}
		_, ev := explainParts(t, whole(func(d map[string]string) { d[advKey+"/found"], d[advKey+"/next_what"] = c.found, c.next }), src, answer.Builder{})
		if ev.Discloses != c.ref || (ev.RefusalOf == "") != (c.ref != "") {
			t.Errorf("%s: the event names %q and the refusal %q; want %q", name, ev.Discloses, ev.RefusalOf, c.ref)
		}
	}
}

type subjectAndRefusal struct{ aboutFacts }

func (*subjectAndRefusal) RefusedUnread(context.Context, explanation.Subject, string) (bool, error) {
	return true, nil
}
