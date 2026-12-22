package explanation_test

// A1649: which outcomes the pack explains by the Outcome verdict is read from the pack's own template keys (`<outcome>/<VERDICT>`), never named in core (INV-14). SYNTHETIC.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

func TestTheOutcomesExplainedByVerdictAreThoseWhoseTemplatesAreKeyedByAVerdict(t *testing.T) {
	raw := []byte(`{"syn.outcome.one/ACHIEVED": "One done.", "syn.outcome.one/NOT_ACHIEVED": "One not done.", "syn.outcome.two/SUCCESS_CONFIRMED": "Two.", "syn.outcome.three/NOT_ACHIEVED": "Three not done."}`)
	tpl, err := explanation.ParseTemplates(map[string][]byte{"xx-YY": raw})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"syn.outcome.one": true, "syn.outcome.three": true}
	if got := tpl.ExplainedByVerdict(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// A1650, A1655: the reasons of a Trust REJECT the pack declares explainable are read from its template keys `<outcome>/REJECT_<REASON>` of the one outcome asked about.
func TestTheExplainableRejectsAreThoseWhoseTemplatesAreKeyedRejectAndTheReason(t *testing.T) {
	raw := []byte(`{"syn.outcome.one/REJECT_SYN_REASON": "Declined.", "syn.outcome.one/SUCCESS_CONFIRMED": "One.", "syn.outcome.two/REJECT_OTHER": "Two.", "syn.outcome.one/REJECT_": "none"}`)
	tpl, err := explanation.ParseTemplates(map[string][]byte{"xx-YY": raw})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tpl.ExplainableRejects("syn.outcome.one"), map[string]bool{"SYN_REASON": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := tpl.ExplainableRejects("syn.outcome.none"); len(got) != 0 {
		t.Errorf("an outcome with no REJECT key: %v", got)
	}
}
