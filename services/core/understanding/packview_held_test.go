package understanding_test

// GW1, ruling A1396 (REQ-INT-001, REQ-TRU-003; INV-12, INV-14; AGENT-09): the gate's view of a node names the Resource slots whose subject Trust resolves from what the principal holds, with the
// kind each is of. The view reads them from the pack's data; the core names no kind. SYNTHETIC data.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
)

func heldPack(slot string) []byte {
	return []byte(`{"pack_id":"vert","pack_version":"1.0.0","outcome_definitions":[],"intent_nodes":[{"node_id":"vert.thing.change","pack":"vert","pack_version":"1.0.0","outcome_definitions":[],"slots":[` + slot + `]}]}`)
}

func TestAResourceSlotResolvedFromWhatThePrincipalHoldsIsInTheView(t *testing.T) {
	v, err := understanding.NewPackView(heldPack(`{"name":"subject_resource","type":"Resource","resource_kind":"vert.thing","required":true,"resolution":"principal_held"},{"name":"other","type":"Reference"}`))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := v.Node("vert.thing.change")
	if want := map[string]string{"subject_resource": "vert.thing"}; !reflect.DeepEqual(n.Held, want) {
		t.Errorf("Held = %v, want %v", n.Held, want)
	}
	n.Held["x"] = "y" // the view hands out a copy
	if again, _ := v.Node("vert.thing.change"); len(again.Held) != 1 {
		t.Errorf("the view's own map changed: %v", again.Held)
	}
}

func TestASlotResolvedByASearchOrNotAtAllIsNotHeld(t *testing.T) {
	for _, slot := range []string{
		`{"name":"subject_resource","type":"Resource","resource_kind":"vert.thing","required":true,"resolution":"candidate_search"}`,
		`{"name":"subject_resource","type":"Resource","resource_kind":"vert.thing","required":true}`,
	} {
		v, err := understanding.NewPackView(heldPack(slot))
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := v.Node("vert.thing.change"); len(n.Held) != 0 {
			t.Errorf("Held = %v for %s, want none", n.Held, slot)
		}
	}
}

func TestAHeldSlotThatIsNotAResourceSlotOfAKindIsRefused(t *testing.T) {
	for _, slot := range []string{
		`{"name":"subject_resource","type":"Reference","resolution":"principal_held"}`,
		`{"name":"subject_resource","type":"Resource","resolution":"principal_held"}`,
		`{"name":"subject_resource","type":"Resource","resource_kind":"Bad Kind","resolution":"principal_held"}`,
	} {
		_, err := understanding.NewPackView(heldPack(slot))
		if !errors.Is(err, understanding.ErrPack) || strings.Contains(err.Error(), "vert") {
			t.Errorf("%s: err = %v, want ErrPack naming nothing of the pack", slot, err)
		}
	}
}
