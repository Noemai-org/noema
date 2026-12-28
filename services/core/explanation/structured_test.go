package explanation_test

// A1957 (REQ-EXP-001, REQ-EXP-002, REQ-UI-001; INV-04, INV-13): the answer in parts is recorded with the explanation. Its words are the pack's templates, `done.verified` comes from Outcome verdicts
// alone, and an answer that cannot be made whole is not recorded in part: the claims stand without it. SYNTHETIC texts.

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/answer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type verdictFacts struct {
	fakeFacts
	vs []contracts.EnumsV1Verdict
}

func (v *verdictFacts) FactsAndVerdicts(ctx context.Context, s explanation.Subject, id string) (contracts.ExplanationFactsV3, []contracts.EnumsV1Verdict, error) {
	f, err := v.Facts(ctx, s, id)
	return f, v.vs, err
}

func explainParts(t *testing.T, doc map[string]string, src explanation.FactsSource, b explanation.AnswerBuilder) (explanation.Explanation, explanation.Event) {
	t.Helper()
	rec := &fakeRecorder{}
	e, err := explanation.NewExplainer(explanation.Config{Templates: partTemplates(t, doc).WithMaskingLimits(packMaskingLimits(t)), Forbidden: forbid, Facts: src, Recorder: rec, Timeout: time.Second, Answers: b})
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Explain(context.Background(), subject, "dec_01J9X3")
	if err != nil || got.Blocked || len(rec.events) != 1 || !rec.events[0].Rendered || rec.events[0].Text != advSummary {
		t.Fatalf("%+v, %v, events %+v; the explanation itself always stands", got, err, rec.events)
	}
	return got, rec.events[0]
}

func whole(edit func(doc map[string]string)) map[string]string {
	doc := map[string]string{advKey: advSummary, advKey + "/found": "Found.", advKey + "/not_known_what": "Something.", advKey + "/not_known_why": "Because.", advKey + "/advice_do": "Do this.",
		advKey + "/advice_do_not": advText, advKey + "/next_what": "We will look again.", advKey + "/next_when": "Soon."}
	if edit != nil {
		edit(doc)
	}
	return doc
}

func TestRES03TheAnswerInPartsIsRecordedInThePacksWords(t *testing.T) {
	ok, not := contracts.EnumsV1VerdictACHIEVED, contracts.EnumsV1VerdictUNKNOWN
	var want explanation.Answer
	if err := json.Unmarshal([]byte(`{"schema_version":"1.0","found":["Found."],"not_known":[{"what":"Something.","why":"Because."}],"done":{"summary":"`+advSummary+`","verified":false},
		"advice":{"do":["Do this."],"do_not":["`+advText+`"]},"next":{"what":"We will look again.","when":"Soon."}}`), &want); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		vs       []contracts.EnumsV1Verdict
		verified bool
	}{"a read": {}, "an achieved write": {[]contracts.EnumsV1Verdict{ok}, true}, "an unknown outcome": {[]contracts.EnumsV1Verdict{not}, false}, "one of two achieved": {[]contracts.EnumsV1Verdict{ok, not}, false}} {
		got, ev := explainParts(t, whole(nil), &verdictFacts{fakeFacts: fakeFacts{f: advFacts("SYN_ADVICE")}, vs: c.vs}, answer.Builder{})
		w := want
		w.Done.Verified = c.verified
		if ev.Answer == nil || !reflect.DeepEqual(*ev.Answer, w) || got.NoAnswer != "" {
			t.Errorf("%s: %+v (%q); want %+v", name, ev.Answer, got.NoAnswer, w)
		}
	}
	// A source that gives no verdict never makes an answer verified; with no advice in the facts a template gives none.
	_, ev := explainParts(t, whole(nil), &fakeFacts{f: advFacts()}, answer.Builder{})
	if ev.Answer == nil || ev.Answer.Done.Verified || len(ev.Answer.Advice.Do) != 0 || len(ev.Answer.Advice.DoNot) != 0 {
		t.Errorf("no verdict and no advice: %+v", ev.Answer)
	}
	// Only the next step must be worded.
	_, ev = explainParts(t, map[string]string{advKey: advSummary, advKey + "/next_what": "We will look again."}, &fakeFacts{f: advFacts()}, answer.Builder{})
	if ev.Answer == nil || len(ev.Answer.Found)+len(ev.Answer.NotKnown) != 0 || ev.Answer.Next.When != nil {
		t.Errorf("the next step alone: %+v", ev.Answer)
	}
}

func TestRES03AnAnswerThatCannotBeMadeWholeIsNotRecordedInPart(t *testing.T) {
	unknown := []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictUNKNOWN}
	for name, c := range map[string]struct {
		edit func(map[string]string)
		vs   []contracts.EnumsV1Verdict
		b    explanation.AnswerBuilder
		code string
	}{
		"no next step":                      {edit: func(d map[string]string) { delete(d, advKey+"/next_what") }, b: answer.Builder{}, code: explanation.NoAnswerNextStep},
		"a part that cannot be filled":      {edit: func(d map[string]string) { d[advKey+"/found"] = "Found {fact:syn.amount}." }, b: answer.Builder{}, code: explanation.NoAnswerPart},
		"a forbidden claim":                 {edit: func(d map[string]string) { d[advKey+"/next_what"] = "We guarantee it." }, b: answer.Builder{}, code: explanation.NoAnswerPart},
		"a doubt with no reason":            {edit: func(d map[string]string) { delete(d, advKey+"/not_known_why") }, b: answer.Builder{}, code: explanation.NoAnswerContract},
		"an unknown outcome not mentioned":  {edit: func(d map[string]string) { delete(d, advKey+"/not_known_why"); delete(d, advKey+"/not_known_what") }, vs: unknown, b: answer.Builder{}, code: explanation.NoAnswerContract},
		"a composition with no such answer": {},
	} {
		got, ev := explainParts(t, whole(c.edit), &verdictFacts{fakeFacts: fakeFacts{f: advFacts("SYN_ADVICE")}, vs: c.vs}, c.b)
		if ev.Answer != nil || got.NoAnswer != c.code {
			t.Errorf("%s: %+v, %q; want none, %q", name, ev.Answer, got.NoAnswer, c.code)
		}
	}
}

// The event names one template file, so a part of another file could not be proved by it.
func TestRES03APartOfAnotherTemplateFileGivesNoAnswer(t *testing.T) {
	merged, err := partTemplates(t, map[string]string{advKey: advSummary}).Merge(partTemplates(t, map[string]string{advKey + "/next_what": "We will look again."}))
	if err != nil {
		t.Fatal(err)
	}
	rec := &fakeRecorder{}
	e, err := explanation.NewExplainer(explanation.Config{Templates: merged.WithMaskingLimits(packMaskingLimits(t)), Forbidden: forbid, Facts: &fakeFacts{f: advFacts()}, Recorder: rec, Timeout: time.Second, Answers: answer.Builder{}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.Explain(context.Background(), subject, "dec_01J9X3"); err != nil || got.NoAnswer != explanation.NoAnswerPart || rec.events[0].Answer != nil {
		t.Errorf("%+v, %v, %+v", got, err, rec.events)
	}
}

// A1650, A1957: a part of a refusal's text is not a reason of its own, so a pack may give a refusal a next step and the explainer still starts.
func TestRES03APartOfARefusalsTextIsNotAReason(t *testing.T) {
	raw := []byte(`{"syn.outcome.one/REJECT_SYN_REASON": "Declined.", "syn.outcome.one/REJECT_SYN_REASON/next_what": "Ask again."}`)
	tpl, err := explanation.ParseTemplates(map[string][]byte{"xx-YY": raw})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tpl.ExplainableRejects("syn.outcome.one"), map[string]bool{"SYN_REASON": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
