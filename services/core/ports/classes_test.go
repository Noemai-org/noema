package ports_test

// PCK-07 D7 (A1073; SoT BD-08, INV-05, REQ-CAP-002): the consequence classes of integration-contract.v3, read the way the core reads them, say what the original BD-08 said. Over the real
// fintech pack: the capabilities the pack marks `prohibited` are exactly the ones whose class is not callable. A capability with no class is prohibited, and one that originates a value
// transfer cannot be bound. The twin of tools/contracts/test_pck07_integration_contract_v3.py, so the core's own CI exercises the property. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/ports"
)

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

type packCaps struct {
	Capabilities []struct {
		CapabilityID string `json:"capability_id"`
		Prohibited   bool   `json:"prohibited"`
	} `json:"capabilities"`
}

type contractV3 struct {
	CapabilityClasses []struct {
		CapabilityID     string `json:"capability_id"`
		ConsequenceClass string `json:"consequence_class"`
	} `json:"capability_classes"`
}

func fixtureEntries(c contractV3) []ports.ClassEntry {
	out := make([]ports.ClassEntry, 0, len(c.CapabilityClasses))
	for _, e := range c.CapabilityClasses {
		out = append(out, ports.ClassEntry{CapabilityID: e.CapabilityID, Class: ports.ConsequenceClass(e.ConsequenceClass)})
	}
	return out
}

func realPackAndClasses(t *testing.T) (packCaps, contractV3) {
	t.Helper()
	var p packCaps
	var c contractV3
	readJSON(t, "../../../packs/fintech_v1.json", &p)
	readJSON(t, "../../../contracts/fixtures/valid/integration-contract.v3/synthetic_fintech.json", &c)
	if len(p.Capabilities) == 0 || len(c.CapabilityClasses) == 0 {
		t.Fatal("the pack or the contract fixture holds no capability")
	}
	return p, c
}

func TestTheNonCallableSetIsTheProhibitedSetOfThePack(t *testing.T) {
	p, c := realPackAndClasses(t)
	table, err := ports.ClassTable(fixtureEntries(c))
	if err != nil {
		t.Fatal(err)
	}
	var prohibited, nonCallable []string
	for _, cp := range p.Capabilities {
		if cp.Prohibited {
			prohibited = append(prohibited, cp.CapabilityID)
		}
		if !table[cp.CapabilityID].Callable() { // an id with no class reads as the empty class: not callable
			nonCallable = append(nonCallable, cp.CapabilityID)
		}
	}
	sort.Strings(prohibited)
	sort.Strings(nonCallable)
	if len(prohibited) == 0 || len(prohibited) != len(nonCallable) {
		t.Fatalf("prohibited %v; non-callable %v; want the same non-empty set", prohibited, nonCallable)
	}
	for i := range prohibited {
		if prohibited[i] != nonCallable[i] {
			t.Fatalf("prohibited %v; non-callable %v; want the same set", prohibited, nonCallable)
		}
	}
}

// A1073, one capability at a time: take any capability's class away and it is prohibited.
func TestTakingAClassAwayProhibitsTheCapability(t *testing.T) {
	_, c := realPackAndClasses(t)
	for i, e := range c.CapabilityClasses {
		entries := fixtureEntries(c)
		entries = append(entries[:i:i], entries[i+1:]...)
		table, err := ports.ClassTable(entries)
		if err != nil {
			t.Fatal(err)
		}
		if table[e.CapabilityID].Callable() {
			t.Errorf("%s stayed callable with no class", e.CapabilityID)
		}
	}
}

// INV-05, REQ-CAP-002: whatever archetype a capability that originates a value transfer is given, it cannot be bound, and so no Dispatcher resolves it.
func TestACapabilityThatOriginatesAValueTransferCannotBeBoundToAnyArchetype(t *testing.T) {
	_, c := realPackAndClasses(t)
	found := 0
	for _, e := range c.CapabilityClasses {
		if ports.ConsequenceClass(e.ConsequenceClass) != ports.OriginatesValueTransfer {
			continue
		}
		found++
		for _, a := range ports.Archetypes() {
			if _, err := ports.NewBindings(map[string]ports.Binding{e.CapabilityID: {Archetype: a, Class: ports.OriginatesValueTransfer}}); !errors.Is(err, ports.ErrBindingRefused) {
				t.Errorf("%s was bound to %s: %v", e.CapabilityID, a, err)
			}
		}
	}
	if found == 0 {
		t.Fatal("the fixture holds no capability that originates a value transfer")
	}
}

func TestAClassTableRefusesWhatItCannotRead(t *testing.T) {
	ok := ports.ClassEntry{CapabilityID: "x.cap.a", Class: ports.NoValueTransfer}
	for name, entries := range map[string][]ports.ClassEntry{
		"an id listed twice": {ok, ok},
		"an empty id":        {{CapabilityID: "", Class: ports.NoValueTransfer}},
		"an unknown class":   {{CapabilityID: "x.cap.a", Class: "MOVES_VALUE"}},
		"an empty class":     {{CapabilityID: "x.cap.a"}},
	} {
		if _, err := ports.ClassTable(entries); !errors.Is(err, ports.ErrBindingRefused) {
			t.Errorf("%s: err = %v; want ErrBindingRefused", name, err)
		}
	}
	if table, err := ports.ClassTable([]ports.ClassEntry{ok, {CapabilityID: "x.cap.b", Class: ports.OriginatesValueTransfer}}); err != nil || len(table) != 2 {
		t.Errorf("a valid table: %v, %v", table, err)
	}
}
