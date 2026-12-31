package admission_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// AMB-04 (REQ-AMB-007, INV-02): the reader says whether an INPUT_RECEIVED was spoken from the channel the input gateway recorded. Only the recorded word `text` is typed input: a missing channel, one
// that is not a string and any other word read as spoken (fail closed). An event that is not an INPUT_RECEIVED is never spoken.
func TestOnlyAnInputRecordedAsTextIsNotSpoken(t *testing.T) {
	w := newWorld(t)
	for name, c := range map[string]struct {
		payload map[string]any
		want    bool
	}{
		"text":         {map[string]any{"channel": "text", "request_id": reqID}, false},
		"voice":        {map[string]any{"channel": "voice", "request_id": reqID}, true},
		"another word": {map[string]any{"channel": "Text", "request_id": reqID}, true},
		"no channel":   {map[string]any{"request_id": reqID}, true},
		"not a string": {map[string]any{"channel": 1, "request_id": reqID}, true},
	} {
		id := w.append(t, w.edgeA, tenantA, input("corr_AA11", "operator:usr_01", c.payload))
		if got, err := w.reader.Lookup(ctx(t), tenantA, id); err != nil || got.Spoken != c.want {
			t.Errorf("%s: got %+v (%v), want spoken %v", name, got, err, c.want)
		}
	}
	other := w.append(t, w.edgeA, tenantA, chain.Event{CorrelationID: "corr_AA11", WrittenBy: "core-edge", Actor: "core-edge", EventType: "INPUT_DEDUPLICATED", ObjectRef: "inp_AA11", Payload: map[string]any{"request_id": reqID}})
	if got, err := w.reader.Lookup(ctx(t), tenantA, other); err != nil || got.Spoken {
		t.Errorf("another event: got %+v (%v), want not spoken", got, err)
	}
}
