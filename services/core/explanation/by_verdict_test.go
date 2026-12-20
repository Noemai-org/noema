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
