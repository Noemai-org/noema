package main

// AMB-02 (A1971, REQ-AMB-004, REQ-AMB-007; INV-14, INV-16): what Trust learns of a tenant's questions: which can be shown, and which slots must be heard well. All data is SYNTHETIC.

import (
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func TestAMB02OnlyAQuestionThatCanBeShownIsAQuestion(t *testing.T) {
	texts, err := explanation.ParseTemplates(map[string][]byte{"en-NG": []byte(`{"pack.ask.when": "On which day was it?", "pack.ask.digits": "Is it 0123456789?"}`)})
	if err != nil {
		t.Fatal(err)
	}
	q := packQuestions{clzTenant: {locale: "en-NG", texts: texts, asks: map[string][]slotAsk{"node.a": {{name: "when", key: "pack.ask.when"}, {name: "digits", key: "pack.ask.digits"}, {name: "none", key: "pack.ask.none"}, {name: "keyless"}}}}}
	for slot, want := range map[string]string{"when": "pack.ask.when", "digits": "", "none": "", "keyless": "", "unknown": ""} {
		if got, err := q.SlotQuestion(clzCtx(t), clzTenant, "node.a", slot); err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", slot, got, err, want)
		}
	}
	if got, err := q.SlotQuestion(clzCtx(t), "ten_bb", "node.a", "when"); err != nil || got != "" {
		t.Errorf("another tenant: %q, %v", got, err)
	}
}

// REQ-AMB-007: an amount, a party and a time must be heard well; no other type of slot is asked about for that reason.
func TestAMB04TheSlotsThatMustBeHeardWellAreTheAmountThePartyAndTheTime(t *testing.T) {
	var asks []slotAsk
	for _, kind := range []contracts.IntentSlotV2SlotType{"Reference", "TimeRef", "Resource", "Quantity", "Party"} {
		asks = append(asks, slotAsk{name: "a_" + string(kind), kind: kind})
	}
	got, err := packQuestions{clzTenant: {asks: map[string][]slotAsk{"node.a": asks}}}.KeySlots(clzCtx(t), clzTenant, "node.a")
	if err != nil || !slices.Equal(got, []string{"a_TimeRef", "a_Quantity", "a_Party"}) {
		t.Errorf("%v, %v; want the time, the amount and the party in the pack's order", got, err)
	}
}

// INV-16: whose question it is is never guessed, so a node that is declared twice gives no questions at all.
func TestAMB02ANodeDeclaredTwiceGivesNoQuestions(t *testing.T) {
	node := func(ids ...string) map[string][]byte {
		doc := ""
		for i, id := range ids {
			if i > 0 {
				doc += ","
			}
			doc += `{"node_id":"` + id + `","slots":[{"name":"when","type":"TimeRef","question_key":"pack.ask.when"}]}`
		}
		return map[string][]byte{"pack": []byte(`{"intent_nodes":[` + doc + `]}`)}
	}
	if got, err := slotAsks(evqSet(t, node("node.a", "node.b"), "en-NG")); err != nil || len(got) != 2 {
		t.Fatalf("two nodes: %v, %v", got, err)
	}
	if got, err := slotAsks(evqSet(t, node("node.a", "node.a"), "en-NG")); !errors.Is(err, errQuestionTypes) || got != nil {
		t.Errorf("one node twice: %v, %v; want the refusal", got, err)
	}
}
