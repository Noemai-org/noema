package agentkeys

// BEN-39 P4 (OD-P-228 point 5; record-event.v6 AgentKeyListStateChangedPayload; SYNTHETIC): the payload the recorder writes obeys the contract's rules. The
// append itself is the chain's (record/chain v6 tests); this pins the shape without a database.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestThePayloadFollowsTheContract(t *testing.T) {
	ok := map[string]struct {
		c    Change
		want map[string]any
	}{
		"first load":       {Change{To: StateValid, Digest: "sha256:aa", Generation: 3}, map[string]any{"to_state": "VALID", "digest": "sha256:aa", "generation": int64(3)}},
		"VALID to VALID":   {Change{From: StateValid, To: StateValid, Digest: "sha256:bb", Generation: 4}, map[string]any{"from_state": "VALID", "to_state": "VALID", "digest": "sha256:bb", "generation": int64(4)}},
		"VALID to INVALID": {Change{From: StateValid, To: StateInvalid, Reason: ReasonMissing}, map[string]any{"from_state": "VALID", "to_state": "INVALID", "reason": "MISSING"}},
	}
	for name, tc := range ok {
		got, err := Payload(tc.c)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	for name, c := range map[string]Change{
		"VALID with a reason":      {To: StateValid, Digest: "sha256:aa", Generation: 3, Reason: ReasonMissing},
		"VALID without a digest":   {To: StateValid, Generation: 3},
		"VALID at generation 0":    {To: StateValid, Digest: "sha256:aa"},
		"INVALID with a digest":    {To: StateInvalid, Reason: ReasonUnparsable, Digest: "sha256:aa"},
		"INVALID with no reason":   {To: StateInvalid},
		"the internal hold reason": {To: StateInvalid, Reason: reasonRecordFirst},
		"no state":                 {},
	} {
		if _, err := Payload(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Every reason the reloader can put in an INVALID event is one of the contract's (the internal hold never reaches the Record).
func TestEveryRecordedReasonIsAContractReason(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", "record-event.v6.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for _, r := range s.Defs["AgentKeyListInvalidReason"].Enum {
		allowed[r] = true
	}
	for _, r := range []Reason{ReasonMissing, ReasonUnreadable, ReasonTooLarge, ReasonUnparsable, ReasonSchemaInvalid, ReasonDuplicateID, ReasonDanglingKey,
		ReasonKeyInvalid, ReasonCountExceeded, ReasonTenantMismatch, ReasonGenerationNotHigher} {
		if !allowed[string(r)] {
			t.Errorf("%s is not in the contract", r)
		}
	}
	if allowed[string(reasonRecordFirst)] {
		t.Error("the internal hold reason is a contract reason")
	}
}

func TestTheRecorderRefusesWithoutItsParts(t *testing.T) {
	var r *RecordChanges
	if err := r.RecordKeyListChange(context.Background(), Change{}); err == nil {
		t.Fatal("a nil recorder appended")
	}
	r = &RecordChanges{Timeout: 1, Correlation: func() (string, error) { return "corr_x1", nil }}
	if err := r.RecordKeyListChange(context.Background(), Change{Tenant: "ten_SYNTH01", To: StateValid}); err == nil {
		t.Fatal("no appender, appended")
	}
}
