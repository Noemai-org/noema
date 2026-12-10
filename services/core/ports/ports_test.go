package ports_test

// PCK-07 A1, A3, A4 (A1052, A1071 D5, A1073 D7; INV-14, INV-05, REQ-CAP-002): the generic ports of the core, the four neutral archetypes and the binding of a pack's capability ids to them.
// All data is SYNTHETIC.

import (
	"errors"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/ports"
)

func TestThereAreExactlyFourArchetypesAndEachIsValid(t *testing.T) {
	want := []ports.Archetype{ports.CreateWorkItem, ports.RouteWorkItem, ports.AppendEvidence, ports.LogReference}
	got := ports.Archetypes()
	if len(got) != 4 {
		t.Fatalf("archetypes %v; want exactly the four of A1071", got)
	}
	for i, a := range want {
		if got[i] != a || !a.Valid() {
			t.Errorf("archetype %d = %q valid=%v; want %q valid", i, got[i], got[i].Valid(), a)
		}
	}
	for _, s := range []string{"", "create_work_item", "TRANSFER_VALUE", "CREATE_WORK_ITEM "} {
		if ports.Archetype(s).Valid() {
			t.Errorf("%q is a valid archetype; only the four of A1071 are", s)
		}
	}
}

func TestBindingsResolveBothWaysAndNameNoCapabilityThemselves(t *testing.T) {
	b, err := ports.NewBindings(map[string]ports.Binding{
		"x.cap.a": {Archetype: ports.CreateWorkItem, Class: ports.NoValueTransfer},
		"x.cap.b": {Archetype: ports.RouteWorkItem, Class: ports.NoValueTransfer},
	})
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := b.ArchetypeOf("x.cap.a"); !ok || a != ports.CreateWorkItem {
		t.Errorf("ArchetypeOf a = %q, %v", a, ok)
	}
	if c, ok := b.CapabilityOf(ports.RouteWorkItem); !ok || c != "x.cap.b" {
		t.Errorf("CapabilityOf route = %q, %v", c, ok)
	}
	if _, ok := b.ArchetypeOf("x.cap.unbound"); ok {
		t.Error("an unbound capability resolved to an archetype")
	}
	if _, ok := b.CapabilityOf(ports.LogReference); ok {
		t.Error("an archetype nobody bound resolved to a capability")
	}
	if _, ok := (ports.Bindings{}).ArchetypeOf("x.cap.a"); ok {
		t.Error("the zero Bindings resolved a capability: it must bind nothing")
	}
}

func TestBindingsRefuseWhatCannotBeBound(t *testing.T) {
	ok := ports.Binding{Archetype: ports.CreateWorkItem, Class: ports.NoValueTransfer}
	for name, m := range map[string]map[string]ports.Binding{
		"an empty id":               {"": ok},
		"an unknown archetype":      {"x.cap.a": {Archetype: "TRANSFER_VALUE", Class: ports.NoValueTransfer}},
		"two ids on one archetype":  {"x.cap.a": ok, "x.cap.b": ok},
		"no class (D7)":             {"x.cap.a": {Archetype: ports.CreateWorkItem}},
		"an unknown class":          {"x.cap.a": {Archetype: ports.CreateWorkItem, Class: "SOMETHING_ELSE"}},
		"ORIGINATES_VALUE_TRANSFER": {"x.cap.a": {Archetype: ports.CreateWorkItem, Class: ports.OriginatesValueTransfer}},
	} {
		if _, err := ports.NewBindings(m); !errors.Is(err, ports.ErrBindingRefused) {
			t.Errorf("%s: err = %v; want ErrBindingRefused", name, err)
		}
	}
}

// INV-05, REQ-CAP-002, A1073: a capability that originates a value transfer, and one with no class, has no callable path.
func TestAClassThatOriginatesAValueTransferOrNoClassIsNeverCallable(t *testing.T) {
	for _, c := range []ports.ConsequenceClass{ports.OriginatesValueTransfer, ""} {
		if c.Callable() {
			t.Errorf("class %q is callable; D7 makes it prohibited", c)
		}
	}
	for _, c := range []ports.ConsequenceClass{ports.TransfersValue, ports.NoValueTransfer} {
		if !c.Callable() {
			t.Errorf("class %q is not callable", c)
		}
	}
}

func TestEveryBindingTheSetHoldsIsCallable(t *testing.T) {
	b, err := ports.NewBindings(map[string]ports.Binding{
		"x.cap.a": {Archetype: ports.CreateWorkItem, Class: ports.TransfersValue},
		"x.cap.b": {Archetype: ports.AppendEvidence, Class: ports.NoValueTransfer},
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := b.Capabilities()
	sort.Strings(ids)
	if len(ids) != 2 || ids[0] != "x.cap.a" || ids[1] != "x.cap.b" {
		t.Errorf("capabilities %v", ids)
	}
	for _, id := range ids {
		if c, _ := b.ClassOf(id); !c.Callable() {
			t.Errorf("%s holds the non-callable class %q", id, c)
		}
	}
}
