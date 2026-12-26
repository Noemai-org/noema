package recorder

// RES-03 (REQ-RES-003 "Audit: the explanation claim map includes the advice"; REQ-AUD-002, REQ-AUD-003): the advice is a claim of its own in EXPLANATION_RENDERED, under the rules of the summary's
// claim. SYNTHETIC text; no real wording (A790).

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

const adviceID = tplID + "/advice_do_not"

func withAdvice(a explanation.AdviceText) explanation.Event {
	e := ok("Synthetic summary.")
	e.Advice = &a
	return e
}

func TestRESTheAdviceIsASecondClaimOfTheRenderedEvent(t *testing.T) {
	ev, err := build(subj, withAdvice(explanation.AdviceText{Text: "Synthetic advice.", TemplateID: adviceID, FactIDs: []string{"f1"}}))
	if err != nil {
		t.Fatal(err)
	}
	claims := pl(ev)["claims"].([]any)
	if len(claims) != 2 {
		t.Fatalf("claims %v; want the summary and the advice", claims)
	}
	want := map[string]any{"text": "Synthetic advice.", "disclosed_refs": []string{}, "bound_fact_status": "KNOWN", "fact_ids": []string{"f1"}, "fact_id": "f1", "template_id": adviceID}
	if !reflect.DeepEqual(claims[1], want) {
		t.Errorf("advice claim %v, want %v", claims[1], want)
	}
	if claims[0].(map[string]any)["text"] != "Synthetic summary." {
		t.Errorf("summary claim %v", claims[0])
	}
}

func TestRESAnAdviceTheReconstructionCouldNotServeIsRefused(t *testing.T) {
	good := explanation.AdviceText{Text: "Synthetic advice.", TemplateID: adviceID}
	for name, edit := range map[string]func(*explanation.AdviceText){
		"an empty text":                     func(a *explanation.AdviceText) { a.Text = "" },
		"a text over the limit":             func(a *explanation.AdviceText) { a.Text = strings.Repeat("a", maxClaimText+1) },
		"a long digit run":                  func(a *explanation.AdviceText) { a.Text = "Synthetic 12345." },
		"no template id":                    func(a *explanation.AdviceText) { a.TemplateID = "" },
		"the summary's template id":         func(a *explanation.AdviceText) { a.TemplateID = tplID },
		"a part of another summary":         func(a *explanation.AdviceText) { a.TemplateID = strings.Replace(adviceID, "SUCCESS", "OTHER", 1) },
		"a part name of the wrong shape":    func(a *explanation.AdviceText) { a.TemplateID = tplID + "/Advice Do" },
		"a malformed fact id":               func(a *explanation.AdviceText) { a.FactIDs = []string{"f 1"} },
		"a fact id the advice claims twice": func(a *explanation.AdviceText) { a.FactIDs = []string{"f1", "f1"} },
	} {
		a := good
		edit(&a)
		if _, err := build(subj, withAdvice(a)); err == nil {
			t.Errorf("%s was built", name)
		}
	}
	if _, err := build(subj, withAdvice(good)); err != nil {
		t.Errorf("control: %v", err)
	}
	blocked := explanation.Event{CorrelationID: "corr_c1", Rules: []string{"X"}, Advice: &good}
	if _, err := build(subj, blocked); err == nil {
		t.Error("a blocked event with an advice text was built")
	}
}
