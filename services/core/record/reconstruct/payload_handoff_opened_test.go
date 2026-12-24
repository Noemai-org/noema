package reconstruct

import (
	"reflect"
	"testing"
)

// EXE-18 (A1891, A1110; REQ-AUD-003, REQ-TRU-010; AGENT-13, AGENT-15): the payload of HANDOFF_OPENED under record-event.v4 minor 4.13. SYNTHETIC data only.
func TestAnOpenedHandoffIsServedWithItsReferenceAndNothingElse(t *testing.T) {
	good := map[string]any{"handoff_ref": "hof_01SYNTH0001"}
	if out, defined := servePayload("HANDOFF_OPENED", good); !defined || out.omitted || !reflect.DeepEqual(out.payload, good) {
		t.Fatalf("%+v (defined %v), want %v", out, defined, good)
	}
	for name, bad := range map[string]map[string]any{"another kind of id": {"handoff_ref": "inv_01SYNTH0001"}, "text": {"handoff_ref": "the user said so"}, "none": {}} {
		if out, defined := servePayload("HANDOFF_OPENED", bad); !defined || !out.omitted || out.payload != nil {
			t.Errorf("%s: %+v (defined %v), want the payload omitted", name, out, defined)
		}
	}
}
