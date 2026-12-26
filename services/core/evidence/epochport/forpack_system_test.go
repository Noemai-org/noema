package epochport_test

// EXE-18 (A2035, A1858, A1883, PERD 27.2; REQ-EXE-002; INV-14, INV-19, INV-20; SYNTHETIC): a pack's finished statuses apply only to the system they describe. A handoff whose destination has no
// status, or that goes to another system, changes nothing for the case list, so nothing for the key of any other write.

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/epochport"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func handoffOf(d map[string]any) map[string]any { return d["handoff"].(map[string]any) }

func TestStatusesOfAnotherSystemDoNotTouchTheCaseList(t *testing.T) { // A2035
	elsewhere := terminalPack(t, func(d map[string]any) { // the delivery is read back from a system that is not the case list
		handoffOf(d)["terminal_statuses"] = []any{"OPEN", "Done"}
		for _, c := range d["capabilities"].([]any) {
			c.(map[string]any)["verification"].(map[string]any)["source"] = "syn.src.elsewhere"
		}
	})
	console := terminalPack(t, func(d map[string]any) { // the words are the console's own
		d["handoff"] = map[string]any{"steps": []any{}, "destinations": []any{"CONSOLE"}, "destination_has_status": true, "terminal_statuses": []any{"OPEN", "Done"}}
	})
	for name, pack := range map[string][]byte{"another system": elsewhere, "the console": console} {
		for status, want := range map[string]int{"CLOSED": 2, "OPEN": 1, "ROUTED": 1, "Done": 1} {
			if got := epochFor(t, pack, status); got != want {
				t.Errorf("%s, %s: epoch %d, want %d as today", name, status, got, want)
			}
		}
	}
}

func TestAPackWhoseSystemCannotBeToldIsRefused(t *testing.T) { // INV-19: the words may be the case list's own
	pack := terminalPack(t, func(map[string]any) {})
	s := &epochport.Setup{Cases: &portread.ListReader{}, Kind: "syn.thing", Timeout: 1}
	if got, err := epochport.ForPack(s, pack); got != nil || !errors.Is(err, packdoc.ErrStatusSystem) {
		t.Errorf("no source named: %v %v, want it refused", got, err)
	}
}

// The declaration the finance pack is to carry (no steps, the console alone, no status), added in memory: every epoch, and every key made from one, is what it is today.
func TestAConsoleHandoffKeepsEveryEpochAndKeyOfThePackInUse(t *testing.T) {
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	delete(d, "handoff")
	without, _ := json.Marshal(d)
	d["schema_version"] = "3.1"
	d["handoff"] = map[string]any{"steps": []any{}, "destinations": []any{"CONSOLE"}, "destination_has_status": false}
	with, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	h, err := packdoc.HandoffOf(with)
	if err != nil || h == nil {
		t.Fatalf("handoff %v, err %v", h, err)
	}
	key := func(h *packdoc.Handoff, capability string, epoch int) string {
		e := int64(epoch)
		field, err := h.EpochField(capability, &e, "inv_01SYNA")
		if err != nil {
			t.Fatal(err)
		}
		return crypto.IdempotencyKey(crypto.IdempotencyKeyFields{TenantID: "ten_aa", PrincipalID: "usr_aa", SubjectRef: "syn.thing:T1", LogicalAction: capability, ReasonCode: "SYN_REASON",
			PolicyScope: "syn.pol", LogicalResolutionEpoch: field})
	}
	for _, status := range []string{"OPEN", "ROUTED", "CLOSED", "closed", "Archived"} {
		before, after := epochFor(t, without, status), epochFor(t, with, status)
		if before != after {
			t.Errorf("%s: epoch %d without the handoff, %d with it", status, before, after)
		}
		for _, c := range d["capabilities"].([]any) {
			id := c.(map[string]any)["capability_id"].(string)
			if key(nil, id, before) != key(h, id, after) {
				t.Errorf("%s, %s: the console handoff changed the key", status, id)
			}
		}
	}
}
