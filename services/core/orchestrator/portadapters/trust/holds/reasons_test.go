package holds_test

// TRU-14 (REQ-STM-001; AGENT-15): the words the store accepts are the words of hold-reason.v1.json, no more and no fewer.

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/holds"
)

func TestTheReasonsAreTheContractsOwn(t *testing.T) {
	raw, err := os.ReadFile("../../../../../../contracts/schemas/hold-reason.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs struct {
			HoldReason struct {
				Enum []string `json:"enum"`
			} `json:"HoldReason"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	want, got := append([]string(nil), s.Defs.HoldReason.Enum...), holds.Reasons()
	sort.Strings(want)
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the store accepts %v, hold-reason.v1 lists %v", got, want)
	}
}

func TestARequestWithAReasonOutsideTheListIsRefused(t *testing.T) {
	w := newWorld(t, synth, 10)
	r := req(userA, 1)
	r.Reason = "BECAUSE_I_SAID_SO"
	if _, err := w.store.Admit(ctx(t), r); err == nil {
		t.Error("a reason outside the list was accepted")
	}
	r = req(userA, 1)
	r.TenantID = "ten_zz"
	if _, err := w.store.Admit(ctx(t), r); err == nil {
		t.Error("a request for another tenant was accepted")
	}
}
