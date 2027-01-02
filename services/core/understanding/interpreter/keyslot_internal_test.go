package interpreter

import (
	"encoding/json"
	"testing"
)

// AMB-04 (REQ-AMB-007, REQ-VOI-003; INV-02): heardWell is the core's own rule, so it is held on its own and not only behind the schema gate. These cases kill two hand mutants that SR2 found alive:
// one that drops the upper bound of the scale in reaches, and one that treats unreadable slots as heard well. All data is SYNTHETIC; the threshold is test data.
func heard(t *testing.T, doc string, thresholdBP int) bool {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(doc), &top); err != nil {
		t.Fatal(err)
	}
	return heardWell(top, thresholdBP)
}

func TestAConfidenceOffTheScaleIsNeverHeardWell(t *testing.T) {
	for name, doc := range map[string]string{
		"an utterance above the scale":     `{"source":{"channel":"voice","asr_confidence":10001},"slots":{}}`,
		"a key slot above the scale":       `{"source":{"channel":"voice","asr_confidence":9500},"slots":{"a":{"type":"Quantity","confidence":10001}}}`,
		"a very large key slot confidence": `{"source":{"channel":"voice","asr_confidence":9500},"slots":{"a":{"type":"Party","confidence":99999999}}}`,
	} {
		if heard(t, doc, 8500) {
			t.Errorf("%s: heard well", name)
		}
	}
	if !heard(t, `{"source":{"channel":"voice","asr_confidence":10000},"slots":{"a":{"type":"Quantity","confidence":10000}}}`, 8500) {
		t.Error("the top of the scale itself is heard well and was refused")
	}
}

func TestSlotsThatCannotBeReadAreNeverHeardWell(t *testing.T) {
	for name, doc := range map[string]string{
		"slots as text":   `{"source":{"channel":"voice","asr_confidence":9500},"slots":"x"}`,
		"slots as a list": `{"source":{"channel":"voice","asr_confidence":9500},"slots":[1]}`,
		"a slot as text":  `{"source":{"channel":"voice","asr_confidence":9500},"slots":{"a":"x"}}`,
	} {
		if heard(t, doc, 8500) {
			t.Errorf("%s: heard well", name)
		}
	}
}
