package reconstruct

// A1440 (amends A1090 in part; REQ-AUD-003, REQ-AUD-008, REQ-EXE-009, REQ-EXE-010; INV-31, INV-34, INV-37): the effect slot's events and the work order are one-dispatch and handoff
// authority, so they are shown in AUTHORITY; ACTION holds only the dispatch and the receipt, whose facts reconstruction.v3 requires. SYNTHETIC data only (AGENT-25).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func bodySections(t *testing.T, raw []byte) map[string][]map[string]any {
	t.Helper()
	var body struct {
		Sections []struct {
			Kind  string           `json:"kind"`
			Items []map[string]any `json:"items"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	out := map[string][]map[string]any{}
	for _, s := range body.Sections {
		out[s.Kind] = s.Items
	}
	return out
}

func TestEveryActionItemCarriesTheThreeMembersTheContractRequires(t *testing.T) {
	rows := memChain(t, "ten_synth", "cor_synth", grantStory())
	res := served(t, rows, "ten_synth", "cor_synth", Options{})
	action := bodySections(t, res.Body)["ACTION"]
	if len(action) == 0 {
		t.Fatal("the governed story has a dispatch and a receipt: ACTION is empty")
	}
	for _, it := range action {
		f, _ := it["facts"].(map[string]any)
		for _, k := range []string{"capability_id", "execution_state", "grant_state"} {
			if _, ok := f[k]; !ok {
				t.Errorf("ACTION item %v has no %s (reconstruction.v3.json requires it): %v", it["record_event_id"], k, f)
			}
		}
	}
}

func TestTheSlotEventsAndTheWorkOrderAreAuthorityNotAction(t *testing.T) {
	rows := memChain(t, "ten_synth", "cor_synth", grantStory())
	res := served(t, rows, "ten_synth", "cor_synth", Options{})
	secs := bodySections(t, res.Body)
	in := func(sec string) map[string]bool {
		m := map[string]bool{}
		for _, it := range secs[sec] {
			id, _ := it["record_event_id"].(string)
			m[id] = true
		}
		return m
	}
	byID := map[string]string{}
	for _, r := range rows {
		byID[r.EventID] = r.EventType
	}
	for _, sec := range []string{"AUTHORITY", "ACTION"} {
		for id := range in(sec) {
			et := byID[id]
			isSlot := et == "WORK_ORDER_ISSUED" || len(et) > 12 && et[:12] == "EFFECT_SLOT_"
			if isSlot && sec != "AUTHORITY" {
				t.Errorf("%s is in %s, want AUTHORITY", et, sec)
			}
		}
	}
	seen := map[string]bool{}
	for id := range in("AUTHORITY") {
		seen[byID[id]] = true
	}
	for _, et := range []string{"EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED", "EFFECT_SLOT_UNKNOWN", "EFFECT_SLOT_RELEASED", "WORK_ORDER_ISSUED"} {
		if !seen[et] {
			t.Errorf("%s is not shown in AUTHORITY", et)
		}
	}
}

// A1440, REQ-AUD-003: the whole body of a governed run, as served with its payloads, is committed as a golden file that tools/contracts/test_a1440_reconstruction_sections.py validates against
// reconstruction.v4, and against reconstruction.v3 for everything v3 can name. Update it only for an intended change: go test ./record/reconstruct/ -run GovernedBody -update.
func TestTheBodyOfAGovernedRunMatchesTheGoldenFile(t *testing.T) {
	rows := memChain(t, "ten_synth01", "corr_gov00001", grantStory())
	res := served(t, rows, "ten_synth01", "corr_gov00001", Options{Payloads: true})
	path := filepath.Join("testdata", "governed_body.golden.json")
	if goldenUpdate() {
		if err := os.WriteFile(path, append(res.Body, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden file (run with -update): %v", err)
	}
	if !bytes.Equal(append(res.Body, '\n'), want) {
		t.Errorf("the served body differs from %s", path)
	}
}
