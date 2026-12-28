package trustport

// A1969 (REQ-AMB-005; INV-12, INV-16, INV-21): the Record alone says whether a person chose the reference of an intent version. The Record is a real migrated PostgreSQL. All data is SYNTHETIC.

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestAMB03TheRecordSaysWhetherThePersonChoseTheReference(t *testing.T) {
	const intent = "int_synth01"
	alice, bob := chain.StoredKind(chain.KindEndUser)+":usr_alice", chain.StoredKind(chain.KindEndUser)+":usr_bob"
	type ev struct {
		kind, ref, actor string
		payload          any
		elsewhere        bool
	}
	ask := func(id, slot, mode string) ev {
		return ev{kind: "CLARIFICATION_REQUESTED", ref: id, actor: "core-trust", payload: map[string]any{"clarification_id": id, "slot": slot, "mode": mode}}
	}
	answerBy := func(actor, id string) ev {
		return ev{kind: "CLARIFICATION_ANSWERED", ref: id, actor: actor, payload: map[string]any{"clarification_id": id}}
	}
	answer := func(id string) ev { return answerBy(alice, id) }
	admitBy := func(actor string, v int) ev {
		return ev{kind: "INTENT_ADMITTED", ref: intent, actor: actor, payload: map[string]any{"version": v}}
	}
	admit := func(v int) ev { return admitBy(alice, v) }
	elsewhere := ask("clr_options1", "subject_resource", "OPTIONS")
	elsewhere.elsewhere = true
	first := []ev{admit(1), ask("clr_options1", "subject_resource", "OPTIONS")}
	w, h := historyWorld(t)
	n := 0
	for name, c := range map[string]struct {
		events  []ev
		version int
		want    bool
	}{
		"no answer":                       {first, 1, false},
		"their own choice":                {append(first[:2:2], answer("clr_options1"), admit(2)), 2, true},
		"by one attribute":                {[]ev{admit(1), ask("clr_byattr01", "subject_resource", "ATTRIBUTE"), answer("clr_byattr01"), admit(2)}, 2, true},
		"another slot's question":         {[]ev{admit(1), ask("clr_options1", "question_type", "OPTIONS"), answer("clr_options1"), admit(2)}, 2, false},
		"a text answer":                   {[]ev{admit(1), ask("clr_text0001", "when", "SLOT"), answer("clr_text0001"), admit(2)}, 2, false},
		"a choice, then a text answer":    {append(first[:2:2], answer("clr_options1"), admit(2), ask("clr_text0001", "when", "SLOT"), answer("clr_text0001"), admit(3)), 3, true},
		"a choice, then a new message":    {append(first[:2:2], answer("clr_options1"), admit(2), admit(3)), 3, false},
		"a question the Record lacks":     {[]ev{admit(1), answer("clr_options1"), admit(2)}, 2, false},
		"a version not admitted":          {append(first[:2:2], answer("clr_options1"), admit(2)), 4, false},
		"an answer by someone else":       {append(first[:2:2], answerBy(bob, "clr_options1"), admitBy(bob, 2)), 2, false},
		"another conversation's question": {[]ev{admit(1), elsewhere, answer("clr_options1"), admit(2)}, 2, false},
	} {
		n++
		corr := fmt.Sprintf("corr_CHOICE%02d", n)
		for _, e := range c.events {
			at := corr
			if e.elsewhere {
				at = "corr_ELSEWHERE"
			}
			if err := w.appendAs(t, e.kind, at, e.ref, e.actor, e.payload); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := h.Chose(recCtx(t), recTenant, "usr_alice", corr, intent, c.version, "subject_resource"); err != nil || got != c.want {
			t.Errorf("%s: chose %v, %v; want %v", name, got, err, c.want)
		}
	}
	h = NewClarifyHistory(ClarifyHistoryConfig{Reads: func(string) chain.Queryer { return nil }})
	if got, err := h.Chose(recCtx(t), recTenant, "usr_alice", "corr_CHOICE01", intent, 2, "subject_resource"); !errors.Is(err, ErrClarifyHistory) || got {
		t.Errorf("a tenant with no reader: %v, %v; want the history's error", got, err)
	}
}
