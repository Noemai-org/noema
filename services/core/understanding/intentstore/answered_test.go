package intentstore_test

// A806, A814 item 3 (interim, relayed; REQ-AMB-004; INV-12): AnsweredBy reads, from the tenant's chain, the clarification whose answer created a version of an intent: the answer's event is
// directly before the version's admission, in the same correlation, by the same actor. Anything else is "". All data is SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

func answeredRow(seq int64, kind, objectRef, corrID, actor string, payload map[string]any) chain.Row {
	b, _ := json.Marshal(payload)
	s := string(b)
	return chain.Row{Seq: seq, EventID: "evt_" + kind[:3] + string(rune('A'+seq)), EventType: kind, ObjectRef: objectRef, CorrelationID: corrID, Actor: actor, Payload: &s}
}

func admission(seq int64, intentID string, version int, corrID, actor string) chain.Row {
	return answeredRow(seq, "INTENT_ADMITTED", intentID, corrID, actor, map[string]any{"intent_id": intentID, "version": version, "intent_node": "x.y", "intent_hash": "sha256:" + "0"})
}

func answer(seq int64, clr, corrID, actor string) chain.Row {
	return answeredRow(seq, "CLARIFICATION_ANSWERED", clr, corrID, actor, map[string]any{"clarification_id": clr})
}

const (
	aActor = "user:usr_01"
	aCorr  = "corr_01"
	aInt   = "int_01J9X3"
)

func TestTheClarificationWhoseAnswerCreatedTheVersionIsTheEventRightBeforeItsAdmission(t *testing.T) {
	rows := []chain.Row{admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", aCorr, aActor), admission(3, aInt, 2, aCorr, aActor)}
	if got := intentstore.AnsweredBy(rows, aCorr, aInt, 2); got != "clr_01ABC" {
		t.Errorf("AnsweredBy %q; want clr_01ABC", got)
	}
	if got := intentstore.AnsweredBy(rows, aCorr, aInt, 1); got != "" {
		t.Errorf("version 1 was created by no answer: %q", got)
	}
}

func TestAnythingThatDoesNotMatchExactlyIsNoAnswer(t *testing.T) {
	good := []chain.Row{admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", aCorr, aActor), admission(3, aInt, 2, aCorr, aActor)}
	for name, rows := range map[string][]chain.Row{
		"another correlation":              {admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", "corr_02", aActor), admission(3, aInt, 2, aCorr, aActor)},
		"another actor":                    {admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", aCorr, "user:usr_99"), admission(3, aInt, 2, aCorr, aActor)},
		"an event between them":            {admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", aCorr, aActor), answeredRow(3, "DECISION_MADE", "dec_1", aCorr, aActor, map[string]any{}), admission(4, aInt, 2, aCorr, aActor)},
		"the answer after":                 {admission(1, aInt, 1, aCorr, aActor), admission(2, aInt, 2, aCorr, aActor), answer(3, "clr_01ABC", aCorr, aActor)},
		"no answer before":                 {admission(1, aInt, 1, aCorr, aActor), admission(2, aInt, 2, aCorr, aActor)},
		"an answer of a non-id":            {admission(1, aInt, 1, aCorr, aActor), answer(2, "not-a-clarification", aCorr, aActor), admission(3, aInt, 2, aCorr, aActor)},
		"another intent's version":         {admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", aCorr, aActor), admission(3, "int_01J9X4", 2, aCorr, aActor)},
		"an admission for another version": {admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", aCorr, aActor), admission(3, aInt, 3, aCorr, aActor)},
		"a gap in the chain between them":  {admission(1, aInt, 1, aCorr, aActor), answer(2, "clr_01ABC", aCorr, aActor), admission(5, aInt, 2, aCorr, aActor)},
		"no rows":                          nil,
	} {
		if got := intentstore.AnsweredBy(rows, aCorr, aInt, 2); got != "" {
			t.Errorf("%s: %q; want no answer", name, got)
		}
	}
	// A second admission of the same version (a replay) does not change what the first proved.
	twice := append(append([]chain.Row{}, good...), answer(4, "clr_01ZZZ", aCorr, aActor), admission(5, aInt, 2, aCorr, aActor))
	if got := intentstore.AnsweredBy(twice, aCorr, aInt, 2); got != "" {
		t.Errorf("a version admitted twice: %q; want no answer (the chain is inconsistent, fail closed)", got)
	}
}

func TestLatestOfReadsTheHighestVersionOfTheIntentForTheLoginsTenant(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	for v := 1; v <= 3; v++ {
		if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", v, corr1)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := w.reader("trust_rw", tenantA).LatestOf(ctx(t), "int_01J9X3")
	if err != nil || got.Version != 3 || got.IntentID != "int_01J9X3" {
		t.Errorf("LatestOf %+v, %v; want version 3", got, err)
	}
	if _, err := w.reader("trust_rw", tenantB).LatestOf(ctx(t), "int_01J9X3"); err == nil {
		t.Error("another tenant's login read the intent")
	}
	if _, err := w.reader("trust_rw", tenantA).LatestOf(ctx(t), "int_01JNONE"); err == nil {
		t.Error("an unknown intent was found")
	}
}
