package recorder

// OUT-04, A2157 (REQ-EXP-003, REQ-AUD-001; INV-13): the stored form of an unread refusal. It is the contract's ExplanationNoClaimPayload at 4.15, and an event that says more than that form allows is
// refused. Whether a refusal is an unread one is the Explainer's to say, from the stored rows. SYNTHETIC texts.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const synRefusal = "This service cannot do that."

func refusal(edit func(*explanation.Event)) explanation.Event {
	e := ok(synRefusal)
	e.RefusalOf = "dec_AA01"
	if edit != nil {
		edit(&e)
	}
	return e
}

func TestOUT04AnUnreadRefusalNamesItsDecisionAndTemplateAndNoClaim(t *testing.T) {
	var a explanation.Answer
	if err := json.Unmarshal([]byte(`{"schema_version":"1.0","found":[],"not_known":[],"done":{"summary":"Synthetic.","verified":false},"advice":{"do":[],"do_not":[]},"next":{"what":"Synthetic."}}`), &a); err != nil {
		t.Fatal(err)
	}
	for name, answer := range map[string]*explanation.Answer{"alone": nil, "with the structured answer": &a} {
		ev, err := build(subj, refusal(func(e *explanation.Event) { e.Answer = answer }))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := map[string]any{"decision_id": "dec_AA01", "claims": []any{}, "validator_result": "PASSED", "template_id": tplID, "template_version": version}
		if answer != nil {
			want["answer"] = a
		}
		if ev.EventType != "EXPLANATION_RENDERED" || ev.SchemaVersion != "4.15" || ev.ObjectRef != "exp_c1" || ev.WrittenBy != "core-explainer" || !reflect.DeepEqual(ev.Payload, any(want)) {
			t.Errorf("%s: %+v; want %v at 4.15", name, ev, want)
		}
		raw, err := json.Marshal(ev.Payload)
		if err != nil {
			t.Fatal(err)
		}
		var doc contracts.RecordEventV4ExplanationNoClaimPayload
		if err := json.Unmarshal(raw, &doc); err != nil || !strings.Contains(string(raw), `"claims":[]`) || strings.Contains(string(raw), synRefusal) {
			t.Errorf("%s: %s is not the contract's form: %v", name, raw, err)
		}
	}
}

func TestOUT04WhatTheFormCannotSayIsRefused(t *testing.T) {
	for name, edit := range map[string]func(*explanation.Event){
		"a fact": func(e *explanation.Event) { e.FactIDs = []string{"f1"} },
		"an advice": func(e *explanation.Event) {
			e.Advice = &explanation.AdviceText{Text: "Synthetic.", TemplateID: tplID + "/advice_do"}
		},
		"not a decision":                 func(e *explanation.Event) { e.RefusalOf = "int_AA01" },
		"a decision id with more behind": func(e *explanation.Event) { e.RefusalOf = "dec_AA01\n" },
		"no text":                        func(e *explanation.Event) { e.Text = "" },
		"a text over the limit":          func(e *explanation.Event) { e.Text = strings.Repeat("a", maxClaimText+1) },
		"an unmasked number":             func(e *explanation.Event) { e.Text = "Synthetic 12345." },
		"no template":                    func(e *explanation.Event) { e.TemplateID = "" },
		"a rule":                         func(e *explanation.Event) { e.Rules = []string{"NO_TEMPLATE"} },
		"a blocked event": func(e *explanation.Event) {
			*e = explanation.Event{CorrelationID: "corr_c1", Rules: []string{"NO_TEMPLATE"}, RefusalOf: "dec_AA01"}
		},
	} {
		if ev, err := build(subj, refusal(edit)); err == nil {
			t.Errorf("%s: built %+v", name, ev)
		}
	}
}

// A text with no fact that is not an unread refusal keeps its claim, which says that no fact stands behind it (INV-13).
func TestOUT04EveryOtherTextWithNoFactKeepsItsClaim(t *testing.T) {
	ev, err := build(subj, ok(synRefusal))
	if err != nil || ev.SchemaVersion != "" {
		t.Fatalf("%+v, %v", ev, err)
	}
	c := pl(ev)["claims"].([]any)
	if v, has := c[0].(map[string]any)["bound_fact_status"]; len(c) != 1 || !has || v != nil {
		t.Errorf("claims %v; want one with no fact status", c)
	}
	if _, has := pl(ev)["decision_id"]; has {
		t.Errorf("payload %v names a decision", pl(ev))
	}
}
