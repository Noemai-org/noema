package trustport

// A803 (interim, relayed; A795; REQ-AMB-004; INV-16, INV-21): the two counts the history takes from the Record, over rows as the Record returns them. The tests of the same functions on a
// real Record are in recorder_early_clarify_test.go. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

func askedRow(corr, payload string) chain.Row {
	return chain.Row{EventType: "CLARIFICATION_REQUESTED", CorrelationID: corr, Payload: &payload}
}

func setRow(corr, set string) chain.Row {
	return chain.Row{EventType: "CANDIDATES_RESOLVED", CorrelationID: corr, ObjectRef: set}
}

func TestA803TheQuestionsAskedCountOnlyTheIntentsOwnQuestionsAboutTheSlot(t *testing.T) { // A803 item 3
	rows := []chain.Row{
		askedRow("corr_A", `{"slot":"time_window","round":1}`),
		askedRow("corr_A", `{"slot":"other","round":1}`),
		askedRow("corr_B", `{"slot":"time_window","round":1}`),
		{EventType: "DECISION_MADE", CorrelationID: "corr_A"},
		askedRow("corr_A", `{"slot":"time_window","round":2}`),
	}
	if n, err := questionsAsked(rows, "corr_A", "time_window"); err != nil || n != 2 {
		t.Errorf("asked %d, %v; want 2", n, err)
	}
	if n, err := questionsAsked(rows, "corr_A", "no_such_slot"); err != nil || n != 0 {
		t.Errorf("asked %d, %v; want 0 for a slot never asked", n, err)
	}
	if n, err := questionsAsked(nil, "corr_A", "time_window"); err != nil || n != 0 {
		t.Errorf("asked %d, %v; want 0 for an empty Record", n, err)
	}
}

func TestA803AQuestionRowThatCannotBeReadIsAnErrorNotAnUncountedQuestion(t *testing.T) { // INV-16: a lower round must not come from an unreadable row
	none := chain.Row{EventType: "CLARIFICATION_REQUESTED", CorrelationID: "corr_A"}
	for name, row := range map[string]chain.Row{"no payload": none, "not an object": askedRow("corr_A", `[1]`), "no slot": askedRow("corr_A", `{"round":1}`), "garbage": askedRow("corr_A", `{`)} {
		if _, err := questionsAsked([]chain.Row{row}, "corr_A", "time_window"); !errors.Is(err, ErrClarifyHistory) {
			t.Errorf("%s: err %v, want ErrClarifyHistory", name, err)
		}
	}
	// A question of another intent is not the intent's: it is not read, so it cannot refuse this intent's round.
	if n, err := questionsAsked([]chain.Row{askedRow("corr_B", `{`)}, "corr_A", "time_window"); err != nil || n != 0 {
		t.Errorf("another intent's unreadable row: %d, %v; want 0 and no error", n, err)
	}
}

func TestA803ASetsVersionIsOnePlusTheEarlierSetsOfTheSameIntentInChainOrder(t *testing.T) { // A803 item 2
	rows := []chain.Row{setRow("corr_A", "cns_first01"), setRow("corr_B", "cns_other01"), {EventType: "DECISION_MADE", CorrelationID: "corr_A"}, setRow("corr_A", "cns_second02"), setRow("corr_A", "cns_third003")}
	for set, want := range map[string]int64{"cns_first01": 1, "cns_second02": 2, "cns_third003": 3} {
		if got, err := setVersion(rows, "corr_A", set); err != nil || got != want {
			t.Errorf("%s: version %d, %v; want %d", set, got, err, want)
		}
	}
	if got, err := setVersion(rows, "corr_B", "cns_other01"); err != nil || got != 1 {
		t.Errorf("another intent's first set: %d, %v; want 1", got, err)
	}
	for name, c := range map[string][2]string{"another intent's set": {"corr_A", "cns_other01"}, "a set not in the Record": {"corr_A", "cns_missing9"}} {
		if _, err := setVersion(rows, c[0], c[1]); !errors.Is(err, ErrClarifyHistory) {
			t.Errorf("%s: err %v, want ErrClarifyHistory", name, err)
		}
	}
	if _, err := setVersion(append(rows, setRow("corr_A", "cns_first01")), "corr_A", "cns_first01"); !errors.Is(err, ErrClarifyHistory) {
		t.Errorf("a set recorded twice: err %v, want ErrClarifyHistory", err)
	}
}
