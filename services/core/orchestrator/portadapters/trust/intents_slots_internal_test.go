package trustport

// A543: the RESOLVED slot values of a stored intent, in their canonical text, are what a node's write_when is evaluated over; without them every read intent ended in UNKNOWN INTERNAL_ERROR at T3
// ("a required slot has no value"). REQ-TRU-004, INV-16. No database. SYNTHETIC.

import (
	"testing"
)

func TestResolvedSlotTextIsAResourceRefOrAReferenceValueAndNothingElse(t *testing.T) {
	obj := rcObj(map[string]string{
		"subject":   `{"type":"Resource","status":"RESOLVED","resolved_ref":"res.item:A1"}`,
		"kind":      `{"type":"Reference","value":"STATUS_CHECK"}`,
		"kind2":     `{"type":"Reference","value":"X","status":"RESOLVED"}`,
		"ambiguous": `{"type":"Resource","status":"AMBIGUOUS"}`,
		"absent":    `{"type":"Reference","value":"Y","status":"ABSENT"}`,
		"amount":    `{"type":"Quantity","value":100,"unit":"XTS","status":"RESOLVED"}`,
		"party":     `{"type":"Party","surface_form":"Tunde","status":"RESOLVED"}`,
		"garbled":   `not json`,
	})
	got := resolvedSlotText(obj)
	want := map[string]string{"subject": "res.item:A1", "kind": "STATUS_CHECK", "kind2": "X"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("slot %s = %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}
