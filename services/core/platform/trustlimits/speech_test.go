package trustlimits_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/trustlimits"
)

// AMB-04 (REQ-AMB-007, REQ-VOI-003, AGENT-16; A1970, OD-P-30, OD-P-270): the adopted speech confidence threshold is pack data. The member is optional, so a pack that has not stored it is still a
// pack, and the loader says "not set" and never a number: a consumer can then only treat speech as not heard well. SYNTHETIC data.

func docWithSpeech(v string) string {
	return strings.TrimSuffix(doc("7000", "2500"), "}") + `,"speech_confidence_threshold_bp":` + v + `}`
}

func TestTheSpeechThresholdIsThePacksOwnValue(t *testing.T) {
	for v, want := range map[string]int{"8500": 8500, "9000": 9000, "10000": 10000} {
		l, err := trustlimits.Load(strings.NewReader(docWithSpeech(v)), "samplepack")
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		if got, set, err := l.SpeechConfidenceThresholdBP(); got != want || !set || err != nil {
			t.Errorf("%s: %d, set %v, %v", v, got, set, err)
		}
	}
}

func TestAnAbsentSpeechThresholdIsNotSetAndNeverDefaulted(t *testing.T) {
	l, err := trustlimits.Load(strings.NewReader(doc("7000", "2500")), "samplepack")
	if err != nil {
		t.Fatal(err)
	}
	if got, set, err := l.SpeechConfidenceThresholdBP(); got != 0 || set || err != nil {
		t.Errorf("a pack without the member gives %d, set %v, %v; want 0, false, nil", got, set, err)
	}
	var none trustlimits.Limits
	if got, set, err := none.SpeechConfidenceThresholdBP(); got != 0 || set || !errors.Is(err, trustlimits.ErrNotLoaded) {
		t.Errorf("limits that were not loaded give %d, set %v, %v; want ErrNotLoaded", got, set, err)
	}
}

func TestASpeechThresholdUnderTheAdoptedOneIsRefused(t *testing.T) { // PERD OD-03 row: "a 0.85 key-slot threshold (tighten-only), adopted"
	for _, v := range []string{"8499", "0", "-1", "10001", "0.85", "8500.5", `"8500"`, "true", "null"} {
		mustRefuse(t, "speech threshold "+v, docWithSpeech(v))
		if l, _ := trustlimits.Load(strings.NewReader(docWithSpeech(v)), "samplepack"); l.Loaded() {
			t.Errorf("%s: a refused document is loaded", v)
		}
	}
	mustRefuse(t, "speech threshold twice", strings.TrimSuffix(docWithSpeech("8500"), "}")+`,"speech_confidence_threshold_bp":9000}`)
}

// The pack owner sets the value (OD-P-270). This change stores none, so every spoken turn stays unclear until the pack does.
func TestTheShippedPackIsReadWithOrWithoutTheSpeechThreshold(t *testing.T) {
	f, err := os.Open(packFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	l, err := trustlimits.Load(f, "fin")
	if err != nil {
		t.Fatal(err)
	}
	if got, set, err := l.SpeechConfidenceThresholdBP(); err != nil || set != (got > 0) {
		t.Errorf("%d, set %v, %v", got, set, err)
	}
}
