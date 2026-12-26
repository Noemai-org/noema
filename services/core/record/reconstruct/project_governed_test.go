package reconstruct

// REC-16 (A1090, A1101; REQ-AUD-008, REQ-AUD-003, REQ-EXE-009, REQ-EXE-010; INV-10, INV-11, INV-34): a reconstruction shows every remedy (the effect slot's events), every approval packet and every work
// order of a correlation from the Record alone, and the qualification a write relied on. SYNTHETIC data only (AGENT-25).

import (
	"strings"
	"testing"
)

const (
	testSlotKey = "synth.slot.original_debit:synth.transaction:TX1"
	testHash    = "sha256:abababababababababababababababababababababababababababababababab"
)

func slotPayload() map[string]any {
	return map[string]any{"slot_key": testSlotKey, "slot_epoch": num(1), "grant_id": "grt_synth0001", "capability_id": "synth.cap.reverse_debit"}
}

func governedStory() []stored {
	return []stored{
		{id: "recev_10", eventType: "CONNECTOR_QUALIFIED", objectRef: "con_synthcore", at: "2026-12-10T09:00:00Z", payload: map[string]any{"connector_id": "synth-core", "command": "synth.cap.reverse_debit", "tier": "A",
			"qualified_at": "2026-12-09T10:00:00Z", "valid_until": "2026-12-10T10:00:00Z", "qualification_hash": testHash}},
		{id: "recev_11", eventType: "APPROVAL_PACKET_ISSUED", objectRef: "grt_synth0001", at: "2026-12-10T09:00:01Z", payload: map[string]any{"grant_id": "grt_synth0001", "capability_id": "synth.cap.reverse_debit", "approval_packet_hash": testHash}},
		{id: "recev_12", eventType: "APPROVAL_GRANTED", objectRef: "grt_synth0001", at: "2026-12-10T09:00:02Z", payload: map[string]any{"grant_id": "grt_synth0001", "approval_packet_hash": testHash}},
		{id: "recev_13", eventType: "EFFECT_SLOT_RESERVED", objectRef: "grt_synth0001", at: "2026-12-10T09:00:03Z", payload: slotPayload()},
		{id: "recev_14", eventType: "EFFECT_SLOT_DISPATCHED", objectRef: "grt_synth0001", at: "2026-12-10T09:00:04Z", payload: slotPayload()},
		{id: "recev_15", eventType: "EFFECT_SLOT_APPLIED", objectRef: "grt_synth0001", at: "2026-12-10T09:00:05Z", payload: slotPayload()},
		{id: "recev_16", eventType: "WORK_ORDER_ISSUED", objectRef: "grt_synth0002", at: "2026-12-10T09:00:06Z", payload: map[string]any{"grant_id": "grt_synth0002", "capability_id": "synth.cap.reverse_debit",
			"connector_id": "synth-core", "tier": "C", "slot_key": testSlotKey, "slot_epoch": num(1)}},
	}
}

func itemFor(t *testing.T, items []item, id string) item {
	t.Helper()
	for _, it := range items {
		if it.value["record_event_id"] == id {
			return it
		}
	}
	t.Fatalf("no item for event %s: the Record holds it and the reconstruction does not show it", id)
	return item{}
}

func TestEveryRemedyPacketAndWorkOrderOfTheRecordIsInTheReconstruction(t *testing.T) {
	items, err := project(governedStory())
	if err != nil {
		t.Fatal(err)
	}
	for id, section := range map[string]string{"recev_10": secAuthority, "recev_11": secAuthority, "recev_12": secAuthority, "recev_13": secAuthority, "recev_14": secAuthority, "recev_15": secAuthority, "recev_16": secAuthority} {
		if got := itemFor(t, items, id).section; got != section {
			t.Errorf("%s is in %s, want %s", id, got, section)
		}
	}
}

func TestARemedyShowsItsSlotAndItsState(t *testing.T) {
	items, _ := project(governedStory())
	for id, state := range map[string]string{"recev_13": "RESERVED", "recev_14": "DISPATCHED", "recev_15": "APPLIED"} {
		f := itemFor(t, items, id).value["facts"].(map[string]any)
		if f["slot_state"] != state || f["grant_id"] != "grt_synth0001" || f["capability_id"] != "synth.cap.reverse_debit" || f["slot_epoch"] != int64(1) {
			t.Errorf("%s facts %v", id, f)
		}
		if k, _ := f["slot_key"].(string); !strings.HasPrefix(k, "synth.slot.original_debit:") {
			t.Errorf("%s slot key %v", id, f["slot_key"])
		}
	}
}

func TestAPacketShowsTheHashOfWhatTheApproverSaw(t *testing.T) {
	items, _ := project(governedStory())
	for _, id := range []string{"recev_11", "recev_12"} {
		f := itemFor(t, items, id).value["facts"].(map[string]any)
		if f["approval_packet_hash"] != mask(testHash) {
			t.Errorf("%s: the hash is %v; want it as the contract admits a fact (A278, A331)", id, f["approval_packet_hash"])
		}
	}
}

func TestAWorkOrderAndAQualificationShowWhatTheyNameAndNothingElse(t *testing.T) {
	story := governedStory()
	story[6].payload["note"] = "call the user"
	story[0].payload["signature"] = "x"
	items, err := project(story)
	if err != nil {
		t.Fatal(err)
	}
	wo := itemFor(t, items, "recev_16").value["facts"].(map[string]any)
	if wo["tier"] != "C" || wo["connector_id"] != "synth-core" || wo["grant_id"] != "grt_synth0002" {
		t.Errorf("work order facts %v", wo)
	}
	q := itemFor(t, items, "recev_10").value["facts"].(map[string]any)
	if q["tier"] != "A" || q["qualification_hash"] != mask(testHash) || q["valid_until"] == nil {
		t.Errorf("qualification facts %v", q)
	}
	for _, f := range []map[string]any{wo, q} {
		for _, banned := range []string{"note", "signature"} {
			if _, ok := f[banned]; ok {
				t.Errorf("a payload key that is not in the projection (%s) was served", banned)
			}
		}
	}
}

func TestAFactOutsideItsContractTypeIsRefusedNotServed(t *testing.T) {
	for name, mutate := range map[string]func([]stored){
		"a tier that is not A, B or C":    func(e []stored) { e[0].payload["tier"] = "D" },
		"a work order that is not tier C": func(e []stored) { e[6].payload["tier"] = "A" },
		"a hash that is not a digest":     func(e []stored) { e[1].payload["approval_packet_hash"] = "not a hash" },
		"an epoch of zero":                func(e []stored) { e[3].payload["slot_epoch"] = num(0) },
	} {
		t.Run(name, func(t *testing.T) {
			story := governedStory()
			mutate(story)
			if _, err := project(story); err == nil {
				t.Fatal("the reconstruction served a fact that is outside its contract type")
			}
		})
	}
}

// EXE-18 (A1891; REQ-AUD-003): Outcome's verdict that a handoff was opened names no receipt and no capability. It does not stop the reconstruction of its correlation, and it is no fact about a write.
func TestAVerdictAboutAHandoffDoesNotStopTheReconstruction(t *testing.T) {
	story := append(governedStory(), stored{id: "recev_20", eventType: "VERDICT", objectRef: "hof_synth0001", at: "2026-12-10T09:01:00Z", payload: map[string]any{"schema_version": "1.0", "handoff_ref": "hof_synth0001",
		"basis": "OPENED", "verdict": map[string]any{"verdict": "ACHIEVED", "evidence_reads": []any{"recev_19"}, "verified_at": "2026-12-10T09:01:00.000Z"}}})
	items, err := project(story)
	if err != nil || len(items) != len(governedStory()) {
		t.Fatalf("%d items, %v; want the %d of the write path", len(items), err, len(governedStory()))
	}
}
