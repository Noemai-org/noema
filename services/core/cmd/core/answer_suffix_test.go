package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// AMB-03 (REQ-AMB-004, REQ-AMB-005): transactions alike in amount, name, time and own account are told apart by the account each went to, as the source states it. The pack's wording here is SYNTHETIC;
// the real wording is the pack's (A1053).

// packSuffix binds the other party's last four digits, shows them, and gives the wording for a set where the source left one out.
func packSuffix(t *testing.T) func(string) string {
	return func(pack string) string {
		t.Helper()
		var doc map[string]any
		if err := json.Unmarshal([]byte(pack), &doc); err != nil {
			t.Fatal(err)
		}
		doc["candidate_features"] = append(doc["candidate_features"].([]any), map[string]any{"key": "xz", "value_type": "STRING", "source_role": "PARTY_CONTAINER_SUFFIX"})
		for _, n := range doc["intent_nodes"].([]any) {
			if d, ok := n.(map[string]any)["disambiguation"].(map[string]any); ok && d["display_template"] != nil {
				d["display_template_fallback"] = d["display_template"]
				d["display_template"] = "{attr:occurred_at}, to the one ending {attr:xz}"
			}
		}
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
}

// alike makes the two transactions of the world the same but for the account each went to.
func alike(t *testing.T, first, second string) (*fupWorld, contracts.ClarificationV1) {
	t.Helper()
	w := newFupWorld(t, packWords(t, "the", "one", "ending"), packSuffix(t))
	rows := w.source.rows[clzUser]
	rows[1]["occurred_at"], rows[1]["counterparty"], rows[1]["account_ref"] = rows[0]["occurred_at"], rows[0]["counterparty"], rows[0]["account_ref"]
	for i, last4 := range []string{first, second} {
		if last4 != "" {
			rows[i]["counterparty_account_last4"] = last4
		}
	}
	return w, w.ask()
}

func labelsOf(q contracts.ClarificationV1) string {
	var out []string
	for _, o := range *q.Options {
		out = append(out, string(o.Label))
	}
	return strings.Join(out, " | ")
}

func TestAMB03ThePersonNamesTheAccountATransactionWentTo(t *testing.T) {
	for text, id := range map[string]string{"The one ending 3334": "TX0001", "the one ending 4594": "TX0002"} {
		w, q := alike(t, "3334", "4594")
		if got := labelsOf(q); !strings.Contains(got, "to the one ending 3334") || !strings.Contains(got, "to the one ending 4594") {
			t.Fatalf("options %s", got)
		}
		w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), text))
		w.idle()
		w.settledOn(text, id)
	}
}

// Where the source left one out, no option shows it, and words that name it choose nothing.
func TestAMB03AnAccountTheSourceLeftOutOfOneIsShownForNone(t *testing.T) {
	w, q := alike(t, "3334", "")
	if got := labelsOf(q); strings.Contains(got, "3334") || strings.Contains(got, "to the one ending") {
		t.Fatalf("options %s", got)
	}
	w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), "The one ending 3334"))
	w.idle()
	if got := w.latest(); got.Slot.Status == "RESOLVED" {
		t.Errorf("stored %+v; words no option holds chose one", got)
	}
}

// AGENT-15, AGENT-16: with no binding in the pack the options read as they did, and a pack that binds the value and shows it must say how a set without it reads.
func TestAMB03TheWordingForASetWithoutTheValueIsThePacks(t *testing.T) {
	w := newFupWorld(t, packWords(t, "the", "one", "ending"))
	before := labelsOf(w.ask())
	w = newFupWorld(t, packWords(t, "the", "one", "ending"))
	for i, last4 := range []string{"3334", "4594"} {
		w.source.rows[clzUser][i]["counterparty_account_last4"] = last4
	}
	if after := labelsOf(w.ask()); after != before {
		t.Errorf("options %s; without a binding they read %s", after, before)
	}
	pack := w.pack.Pack
	table, err := candidatefields.Parse([]byte(packSuffix(t)(string(pack))))
	if err != nil {
		t.Fatal(err)
	}
	if key, ok := table.Key(sourceread.SourceRole("PARTY_CONTAINER_SUFFIX")); !ok || key != "xz" {
		t.Errorf("key %q", key)
	}
	data, err := candidateDataFrom([]byte(packSuffix(t)(string(pack))))
	if err != nil || data.fallbackTemplate == "" || data.fallbackTemplate == data.displayTemplate {
		t.Errorf("data %+v, %v", data, err)
	}
	one := strings.Replace(packSuffix(t)(string(pack)), `"display_template_fallback":"`, `"display_template_fallback":"other `, 1)
	if _, err := candidateDataFrom([]byte(one)); err == nil {
		t.Error("two nodes that word it differently were taken")
	}
}
