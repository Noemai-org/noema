package explanation_test

// RES-03 (REQ-RES-003, POC-FR-14, US-04; REQ-EXP-002, INV-13, INV-14): when the facts carry the pack's advice, the answer holds the pack's advice text or there is no answer. An advice with no
// template blocks the explanation ("If the template is missing, the explanation is blocked"); it is never dropped with the rest shown as if all were well. Every sentence and code here is
// SYNTHETIC and labelled so: the wording a person reads is a person's (A790, OD-P-148) and is not in this file.

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const (
	advClass   = "SYN_CLASS_PENDING"
	advKey     = partOutcome + "/" + advClass
	advSummary = "Synthetic summary text."
	advText    = "Synthetic advice text."
)

func advFacts(codes ...string) contracts.ExplanationFactsV3 {
	f := facts(partOutcome, advClass)
	f.CorrelationId, f.Advice = "corr_t1", codes
	return f
}

func explainAdvice(t *testing.T, doc map[string]string, f contracts.ExplanationFactsV3) (explanation.Explanation, []explanation.Event) {
	t.Helper()
	rec := &fakeRecorder{}
	got, err := newExplainer(t, partTemplates(t, doc), &fakeFacts{f: f}, rec).Explain(context.Background(), subject, "dec_01J9X3")
	if err != nil {
		t.Fatal(err)
	}
	return got, rec.events
}

func wantBlocked(t *testing.T, name, rule string, got explanation.Explanation, events []explanation.Event) {
	t.Helper()
	if !got.Blocked || got.Text != "" || !reflect.DeepEqual(got.Rules, []string{rule}) {
		t.Errorf("%s: %+v; want a block by %s and no text", name, got, rule)
	}
	if len(events) != 1 || events[0].Rendered || events[0].Text != "" || events[0].Advice != nil || !reflect.DeepEqual(events[0].Rules, []string{rule}) {
		t.Errorf("%s: events %+v; want one EXPLANATION_BLOCKED by %s with no text", name, events, rule)
	}
}

func TestRESAdviceWithNoTemplateBlocksTheAnswerAndIsNeverDropped(t *testing.T) {
	for name, doc := range map[string]map[string]string{
		"no advice template at all":            {advKey: advSummary},
		"only another class's advice":          {advKey: advSummary, partOutcome + "/SYN_OTHER": advSummary, partOutcome + "/SYN_OTHER/advice_do_not": advText},
		"only another part of the same answer": {advKey: advSummary, advKey + "/advice_do": advText},
	} {
		got, events := explainAdvice(t, doc, advFacts("SYN_ADVICE"))
		wantBlocked(t, name, "NO_ADVICE_TEMPLATE", got, events)
	}
}

func TestRESAdviceWithATemplateIsInTheAnswerAndInTheRecordedClaims(t *testing.T) {
	doc := map[string]string{advKey: advSummary, advKey + "/advice_do_not": advText}
	got, events := explainAdvice(t, doc, advFacts("SYN_ADVICE"))
	if got.Blocked || got.Text != advSummary+" "+advText {
		t.Fatalf("explanation %+v; want the summary and then the advice", got)
	}
	want := &explanation.AdviceText{Text: advText, TemplateID: "en-NG/" + advKey + "/advice_do_not"}
	if len(events) != 1 || !events[0].Rendered || events[0].Text != advSummary || events[0].Advice == nil || events[0].Advice.Text != want.Text || events[0].Advice.TemplateID != want.TemplateID {
		t.Fatalf("events %+v; want the summary and the advice as its own claim", events)
	}
}

// The facts carry no advice: the answer is what it was, whatever the pack holds. A template alone never gives advice.
func TestRESNoAdviceInTheFactsGivesNoAdviceInTheAnswer(t *testing.T) {
	doc := map[string]string{advKey: advSummary, advKey + "/advice_do_not": advText}
	for name, f := range map[string]contracts.ExplanationFactsV3{"none": advFacts(), "nil": func() contracts.ExplanationFactsV3 { x := advFacts(); x.Advice = nil; return x }()} {
		got, events := explainAdvice(t, doc, f)
		if got.Blocked || got.Text != advSummary || len(events) != 1 || events[0].Advice != nil {
			t.Errorf("%s: %+v, events %+v; want the summary alone", name, got, events)
		}
	}
}

// The advice goes through the same checks as the summary: a forbidden claim, an unmasked number and an unfilled slot each block the whole answer.
func TestRESAdviceIsValidatedLikeTheSummaryAndBlocksTheWholeAnswer(t *testing.T) {
	for name, c := range map[string]struct{ advice, rule string }{
		"a forbidden claim": {"Synthetic guarantee.", "FORBIDDEN_CLAIM"},
		"an unfilled slot":  {"Synthetic {fact:syn.amount}.", "SLOT_UNRESOLVED"},
	} {
		got, events := explainAdvice(t, map[string]string{advKey: advSummary, advKey + "/advice_do_not": c.advice}, advFacts("SYN_ADVICE"))
		wantBlocked(t, name, c.rule, got, events)
	}
}

// Two packs' files can hold the two texts (Merge). The event names one template version, so an advice of another file is not provable by it: blocked.
func TestRESAdviceOfAnotherTemplateFileThanTheSummarysIsBlocked(t *testing.T) {
	a, b := partTemplates(t, map[string]string{advKey: advSummary}), partTemplates(t, map[string]string{advKey + "/advice_do_not": advText})
	merged, err := a.Merge(b)
	if err != nil {
		t.Fatal(err)
	}
	rec := &fakeRecorder{}
	got, err := newExplainer(t, merged.WithMaskingLimits(packMaskingLimits(t)), &fakeFacts{f: advFacts("SYN_ADVICE")}, rec).Explain(context.Background(), subject, "dec_01J9X3")
	if err != nil {
		t.Fatal(err)
	}
	wantBlocked(t, "another file", "ADVICE_TEMPLATE_VERSION", got, rec.events)
}

// The advice's own facts are named, so its claim is bound to what filled it (INV-13).
func TestRESAdviceFilledFromAFactNamesTheFact(t *testing.T) {
	f := withFacts(fact("f1", "syn.amount", known, "XTA 5,000"))
	f.OutcomeId, f.Classification, f.Advice = partOutcome, advClass, []string{"SYN_ADVICE"}
	got, events := explainAdvice(t, map[string]string{advKey: advSummary, advKey + "/advice_do_not": "Synthetic advice {fact:syn.amount}."}, f)
	if got.Blocked || !strings.HasSuffix(got.Text, "Synthetic advice XTA 5,000.") {
		t.Fatalf("explanation %+v", got)
	}
	if len(events) != 1 || events[0].Advice == nil || !reflect.DeepEqual(events[0].Advice.FactIDs, []string{"f1"}) || len(events[0].FactIDs) != 0 {
		t.Fatalf("events %+v; want the fact on the advice and none on the summary", events)
	}
}

// Each part passes on its own and the two together claim what the pack forbids: the text a person reads is the one that is checked, so the answer is blocked.
func TestRESTheJoinedTextIsCheckedForAClaimThatOnlyTheTwoPartsMake(t *testing.T) {
	doc := map[string]string{advKey: "Synthetic summary text. It is", advKey + "/advice_do_not": "certain. Synthetic advice text."}
	rec := &fakeRecorder{}
	e, err := explanation.NewExplainer(explanation.Config{Templates: partTemplates(t, doc), Forbidden: map[string][]string{"en-NG": {`(?i)\bis certain\b`}}, Facts: &fakeFacts{f: advFacts("SYN_ADVICE")}, Recorder: rec, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Explain(context.Background(), subject, "dec_01J9X3")
	if err != nil || !got.Blocked || got.Text != "" || !slices.Contains(got.Rules, "FORBIDDEN_CLAIM") {
		t.Errorf("%+v, %v; want a block by FORBIDDEN_CLAIM and no text", got, err)
	}
	if len(rec.events) != 1 || rec.events[0].Rendered || rec.events[0].Text != "" || rec.events[0].Advice != nil {
		t.Errorf("events %+v; want one EXPLANATION_BLOCKED with no text", rec.events)
	}
}
