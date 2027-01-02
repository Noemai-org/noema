package reconstruct

// TRU-14, A2411, R17 (REQ-AUD-003, REQ-AUD-001; INV-21; SYNTHETIC): a refusal of record-event.v7 that names SECURITY_SIGNAL or CAPABILITY_NOT_ENABLED is served in the reconstruction, its
// reason list is the one enums.v7 lists, and an event of minor 4.14 still is not served with a code that minor does not list.

import (
	"reflect"
	"sort"
	"testing"
)

func TestA2411ARefusalOfMajorSevenIsServedWithTheNewCoreReasons(t *testing.T) {
	for _, code := range []string{"SECURITY_SIGNAL", "CAPABILITY_NOT_ENABLED"} {
		stored := map[string]any{"decision_id": "dec_01ABC", "reason_codes": []any{code}}
		out, defined := servePayloadAt("7.0", "TRUST_REFUSED", stored)
		if !defined || out.omitted || out.payload["decision_id"] != "dec_01ABC" || !reflect.DeepEqual(out.payload["reason_codes"], []any{code}) {
			t.Errorf("%s at 7.0: defined %v, omitted %v, payload %v; want it served whole", code, defined, out.omitted, out.payload)
		}
		old, _ := servePayloadAt("4.14", "TRUST_REFUSED", stored)
		if !old.omitted && old.payload != nil && len(old.payload["reason_codes"].([]any)) != 0 && old.dropped == 0 {
			t.Errorf("%s at 4.14 was served: a minor that does not list the code must not serve it", code)
		}
	}
}

func TestA2411TheRefusalFormOfMajorSevenIsTheContractsOwn(t *testing.T) {
	s := loadSchemas(t)
	enum, _ := s.file(t, "enums.v7.json")["$defs"].(map[string]any)["CoreReasonCode"].(map[string]any)["enum"].([]any)
	var want []string
	for _, v := range enum {
		want = append(want, v.(string))
	}
	got := append([]string(nil), refusalReasonCodesV7.items.enum...)
	sort.Strings(want)
	sort.Strings(got)
	// CAPABILITY_MODE_NOT_SET is in the core list and in both tables, so the two lists must be equal.
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the refusal form of major 7 lists %v, enums.v7.json lists %v", got, want)
	}
	def := s.file(t, "record-event.v7.json")["$defs"].(map[string]any)["TrustRefusedPayload"]
	if def == nil {
		t.Fatal("record-event.v7.json has no TrustRefusedPayload")
	}
}
