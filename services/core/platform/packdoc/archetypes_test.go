package packdoc_test

// EXE-16 (A1893; REQ-EXE-011; INV-14, INV-19): the capability of a step is the pack's word. A pack that has no word has no such step, and one that says two things is refused.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func bindings(rows ...string) func(doc) {
	return func(d doc) {
		out := []any{}
		for i := 0; i+1 < len(rows); i += 2 {
			out = append(out, doc{"capability_id": rows[i], "archetype": rows[i+1]})
		}
		delete(d, "handoff")
		d["schema_version"] = "3.0"
		d["archetype_bindings"] = out
	}
}

func TestTheArchetypesOfAPackAreItsOwnBindings(t *testing.T) {
	kinds, err := packdoc.Archetypes(handoffPack(t, bindings(evidenceCap, "CREATE_WORK_ITEM", referenceCap, "ROUTE_WORK_ITEM")))
	if err != nil || len(kinds) != 2 || kinds[evidenceCap] != packdoc.CreateWorkItem || kinds[referenceCap] != packdoc.RouteWorkItem || kinds[deliverCap] != "" {
		t.Errorf("%v, %v", kinds, err)
	}
}

func TestAPackThatSaysNothingOrTwoThingsOfAnArchetype(t *testing.T) {
	none := handoffPack(t, func(d doc) { delete(d, "handoff"); delete(d, "archetype_bindings"); d["schema_version"] = "3.0" })
	if kinds, err := packdoc.Archetypes(none); err != nil || len(kinds) != 0 {
		t.Errorf("no bindings: %v, %v", kinds, err)
	}
	for name, rows := range map[string][]string{
		"one archetype to two capabilities": {evidenceCap, "CREATE_WORK_ITEM", referenceCap, "CREATE_WORK_ITEM"},
		"one capability to two archetypes":  {evidenceCap, "CREATE_WORK_ITEM", evidenceCap, "ROUTE_WORK_ITEM"},
	} {
		if got, err := packdoc.Archetypes(handoffPack(t, bindings(rows...))); err == nil || got != nil {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	for name, raw := range map[string]string{"not JSON": "{", "a major nobody reads": `{"schema_version":"9.0"}`} {
		if got, err := packdoc.Archetypes([]byte(raw)); err == nil || got != nil {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	for _, v := range []string{"1.0", "2.0"} { // these versions have no such field
		if got, err := packdoc.Archetypes([]byte(`{"schema_version":"` + v + `"}`)); err != nil || len(got) != 0 {
			t.Errorf("%s: %v, %v", v, got, err)
		}
	}
}
