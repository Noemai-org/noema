package trustlimits_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/trustlimits"
)

// A2160 (OD-P-315; REQ-RES-005, REQ-STM-001, AGENT-16): how often a failed evaluation of an ended wait is run again is the pack's own number. The member is optional and never defaulted. SYNTHETIC data.

func docWithRepeats(v string) string {
	return strings.TrimSuffix(doc("7000", "2500"), "}") + `,"failed_evaluation_repeats":` + v + `}`
}

func TestA2160TheRepeatsAreThePacksOwnNumber(t *testing.T) {
	for v, want := range map[string]int{"1": 1, "3": 3, "40": 40} {
		l, err := trustlimits.Load(strings.NewReader(docWithRepeats(v)), "samplepack")
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		if got, set, err := l.FailedEvaluationRepeats(); got != want || !set || err != nil {
			t.Errorf("%s: %d, set %v, %v", v, got, set, err)
		}
	}
}

func TestA2160AnAbsentNumberIsNotSetAndNeverDefaulted(t *testing.T) {
	l, err := trustlimits.Load(strings.NewReader(doc("7000", "2500")), "samplepack")
	if err != nil {
		t.Fatal(err)
	}
	if got, set, err := l.FailedEvaluationRepeats(); got != 0 || set || err != nil {
		t.Errorf("a pack without the member gives %d, set %v, %v; want 0, false, nil", got, set, err)
	}
	var none trustlimits.Limits
	if got, set, err := none.FailedEvaluationRepeats(); got != 0 || set || !errors.Is(err, trustlimits.ErrNotLoaded) {
		t.Errorf("limits that were not loaded give %d, set %v, %v; want ErrNotLoaded", got, set, err)
	}
}

func TestA2160AMalformedOrNegativeNumberRefusesToLoad(t *testing.T) {
	for _, v := range []string{"0", "-1", "1.5", `"2"`, "true", "null", "[]", "99999999999999999999"} {
		mustRefuse(t, "repeats "+v, docWithRepeats(v))
		if l, _ := trustlimits.Load(strings.NewReader(docWithRepeats(v)), "samplepack"); l.Loaded() {
			t.Errorf("%s: a refused document is loaded", v)
		}
	}
	mustRefuse(t, "repeats twice", strings.TrimSuffix(docWithRepeats("2"), "}")+`,"failed_evaluation_repeats":3}`)
}
