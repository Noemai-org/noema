package main

// SYNTHETIC. GW1 (A1326 gap 8; REQ-VER-001, REQ-CAP-007; INV-19, INV-37, INV-38): the verdict of a governed write is read from the target's find_effect, by key, and an answer that is not
// known yet is never an absence.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
)

func TestEffectReadersShareOneSourceBetweenCapabilitiesOfOneEntityAndRefuseTwo(t *testing.T) {
	outcomes, err := newPackOutcomes(wpPackBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	one := &namedSource{name: "one"}
	all := map[string]effectread.Source{}
	for _, id := range governedCapabilities(t) {
		all[id] = one
	}
	if _, err := outcomes.effectReaders(all); err != nil {
		t.Errorf("one source for every governed capability: %v", err)
	}
	refused := 0
	for id := range all {
		split := map[string]effectread.Source{}
		for k, v := range all {
			split[k] = v
		}
		split[id] = &namedSource{name: "two"}
		_, err := outcomes.effectReaders(split)
		if sharesEntity(t, outcomes, id, all) {
			if err == nil {
				t.Errorf("a second connector for the entity of %s must be refused", id)
			}
			refused++
		}
	}
	if refused == 0 {
		t.Fatal("no two governed capabilities of the pack read one entity: the rule was not exercised")
	}
	if _, err := outcomes.effectReaders(map[string]effectread.Source{"x.cap.unknown": one}); err == nil {
		t.Error("a capability the pack binds to no outcome must be refused")
	}
}

// namedSource is a source with a name, so that two of them are two (a value of no size is the same pointer twice).
type namedSource struct {
	effectread.StubSource
	name string
}

// sharesEntity is true when another governed capability reads the same entity as id.
func sharesEntity(t *testing.T, o *packOutcomes, id string, all map[string]effectread.Source) bool {
	t.Helper()
	mine, err := o.targetEntityOf(id)
	if err != nil {
		t.Fatal(err)
	}
	for other := range all {
		if other == id {
			continue
		}
		if e, err := o.targetEntityOf(other); err == nil && e == mine {
			return true
		}
	}
	return false
}
