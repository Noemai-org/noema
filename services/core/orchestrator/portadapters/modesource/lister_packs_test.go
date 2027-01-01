package modesource_test

// UI-08 slice 2 on main's multi-pack sources (A2116): the capabilities screen lists the capabilities of EVERY pack the process holds, each once, in the order of their IDs; a pack that lists none
// adds none. SYNTHETIC packs.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
)

type listedPack struct {
	modesource.Pack
	caps []modesource.Capability
}

func (p listedPack) Capabilities() []modesource.Capability { return p.caps }

func TestTheListerOfSeveralPacksListsEveryCapabilityOnceInOrder(t *testing.T) {
	a := listedPack{caps: []modesource.Capability{{ID: "synth.cap.b", Label: "B"}, {ID: "synth.cap.d", Label: "D"}}}
	b := listedPack{caps: []modesource.Capability{{ID: "synth.cap.a", Label: "A"}, {ID: "synth.cap.b", Label: "B again"}}}
	got := modesource.ListerOf([]modesource.Pack{a, b, nil}).Capabilities()
	want := []modesource.Capability{{ID: "synth.cap.a", Label: "A"}, {ID: "synth.cap.b", Label: "B"}, {ID: "synth.cap.d", Label: "D"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := modesource.ListerOf(nil).Capabilities(); len(got) != 0 {
		t.Fatalf("no packs: %v", got)
	}
}
