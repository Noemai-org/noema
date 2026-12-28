package understanding_test

// AMB-03 (REQ-AMB-005, PUS-01; INV-02, INV-06): the answer to a question about candidates replaces one Resource slot, by the core, and the gate judges the result. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
)

func ambiguousPrev(t *testing.T) (*understanding.Gate, understanding.AdmittedIntent) {
	t.Helper()
	g := gate(t)
	adm, err := g.Admit(raw(t, func(m map[string]any) {
		m["slots"].(map[string]any)["transaction"] = map[string]any{"type": "Resource", "status": "AMBIGUOUS", "surface_form": "the transfer", "confidence": 4000, "candidates_ref": "cns_old"}
	}), session, corr)
	if err != nil {
		t.Fatal(err)
	}
	return g, adm.Intent
}

func TestAMB03AChosenReferenceReplacesTheSlotAndNoneNamesNoTarget(t *testing.T) {
	g, prev := ambiguousPrev(t)
	for _, ref := range []string{"sim.item:TX1", ""} {
		doc, err := understanding.SupersedeWithReference(prev, "transaction", "cns_set1", ref, answeredAt)
		if err != nil {
			t.Fatalf("ref %q: %v", ref, err)
		}
		adm, err := g.Admit(doc, session, corr)
		if err != nil {
			t.Fatalf("ref %q: the gate refused the version: %v", ref, err)
		}
		o := adm.Intent.Object()
		if o.Version != 2 || o.Supersedes == nil || string(*o.Supersedes) != string(prev.Object().IntentId)+"@1" || len(o.Slots) != len(prev.Object().Slots) {
			t.Errorf("ref %q: version %d supersedes %v, %d slots", ref, o.Version, o.Supersedes, len(o.Slots))
		}
		var held struct {
			Slots map[string]map[string]any `json:"slots"`
		}
		if err := json.Unmarshal(doc, &held); err != nil {
			t.Fatal(err)
		}
		slot := held.Slots["transaction"]
		status := "RESOLVED"
		if ref == "" {
			status = "AMBIGUOUS"
		}
		got, named := slot["resolved_ref"]
		if slot["status"] != status || named != (ref != "") || (named && got != ref) || slot["surface_form"] != "the transfer" || slot["candidates_ref"] != "cns_set1" || slot["confidence"] != nil {
			t.Errorf("ref %q: slot %v", ref, slot)
		}
	}
}

func TestAMB03AnAnswerNeverTurnsAnotherSlotIntoAReference(t *testing.T) {
	_, prev := ambiguousPrev(t)
	for name, c := range map[string][2]string{"another type": {"amount", "cns_set1"}, "no slot": {"", "cns_set1"}, "no set": {"transaction", ""}} {
		if doc, err := understanding.SupersedeWithReference(prev, c[0], c[1], "sim.item:TX1", answeredAt); !errors.Is(err, understanding.ErrSlotAnswer) || doc != nil {
			t.Errorf("%s: %s, %v; want ErrSlotAnswer", name, doc, err)
		}
	}
}

// A1969: a selection says which reference is meant, so the pack's flags that said it was not settled go with it; every other flag stays, and "none of these" settles nothing.
func TestAMB03ASelectionClearsTheFlagsItSettlesAndNoOther(t *testing.T) {
	g := gate(t)
	adm, err := g.Admit(raw(t, func(m map[string]any) {
		m["slots"].(map[string]any)["transaction"] = map[string]any{"type": "Resource", "status": "AMBIGUOUS", "surface_form": "the transfer", "confidence": 4000, "candidates_ref": "cns_old"}
		m["ambiguity_flags"] = []any{"INTENT_UNCLEAR", "MANY_MATCH", "NONE_MATCH"}
	}), session, corr)
	if err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]string{"sim.item:TX1": "[INTENT_UNCLEAR]", "": "[INTENT_UNCLEAR MANY_MATCH NONE_MATCH]"} {
		doc, err := understanding.SupersedeWithReference(adm.Intent, "transaction", "cns_set1", ref, answeredAt, "MANY_MATCH", "NONE_MATCH", "OTHER_MATCH")
		if err != nil {
			t.Fatal(err)
		}
		next, err := g.Admit(doc, session, corr)
		if err != nil || fmt.Sprint(next.Intent.Object().AmbiguityFlags) != want {
			t.Errorf("ref %q: flags %v, %v; want %s", ref, next.Intent.Object().AmbiguityFlags, err, want)
		}
	}
}

// AMB-03 (A219; REQ-AUD-001): a version made from a message of its own names that message's recorded input and changes nothing else.
func TestAMB03AVersionMadeFromAMessageNamesThatInputAndNothingElseChanges(t *testing.T) {
	g, prev := ambiguousPrev(t)
	doc, err := understanding.SupersedeWithReference(prev, "transaction", "cns_set1", "sim.item:TX1", answeredAt)
	if err != nil {
		t.Fatal(err)
	}
	named, err := understanding.FromInput(doc, "req_message2")
	if err != nil {
		t.Fatal(err)
	}
	var before, after map[string]any
	if json.Unmarshal(doc, &before) != nil || json.Unmarshal(named, &after) != nil {
		t.Fatal("not a document")
	}
	if after["source"].(map[string]any)["raw_ref"] != "req_message2" {
		t.Errorf("source %v", after["source"])
	}
	before["source"].(map[string]any)["raw_ref"] = "req_message2"
	if !reflect.DeepEqual(before, after) {
		t.Errorf("more than the input changed:\n%s\n%s", doc, named)
	}
	if _, err := g.Admit(named, session, corr); err != nil {
		t.Errorf("the gate refused the version: %v", err)
	}
	for name, c := range map[string][2]string{"no input": {string(doc), ""}, "no source": {`{"slots":{}}`, "req_message2"}, "no document": {`[`, "req_message2"}} {
		if out, err := understanding.FromInput([]byte(c[0]), c[1]); err == nil || out != nil {
			t.Errorf("%s: %s %v", name, out, err)
		}
	}
}
