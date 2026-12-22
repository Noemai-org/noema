package understanding_test

// A946 (amends A905, A922; INV-14, AGENT-04; REQ-INT-001): a pack.v2 that has a Quantity slot and declares no `units[]` is refused when it is loaded. There is no fallback for v2. The
// transitional check of noema#1204 stays for a pack.v1 only (debt entry in status/UND-19-n18.md). The pack's own `schema_version` tells the two apart. SYNTHETIC data.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// withSchema returns pack bytes with the pack's own schema_version set; dropQuantity removes the Quantity slot.
func withSchema(t *testing.T, b []byte, version string, dropQuantity bool) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["schema_version"] = version
	if dropQuantity {
		node := m["intent_nodes"].([]any)[0].(map[string]any)
		kept := []any{}
		for _, s := range node["slots"].([]any) {
			if s.(map[string]any)["type"] != "Quantity" {
				kept = append(kept, s)
			}
		}
		node["slots"] = kept
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAV2PackWithAQuantitySlotAndNoUnitsIsRefusedAtLoad(t *testing.T) { // A946: no fallback for v2
	for _, version := range []string{"2.0", "2.7"} {
		if _, err := understanding.NewPackView(withSchema(t, packWith(t, nil), version, false)); !errors.Is(err, understanding.ErrPack) {
			t.Errorf("schema_version %s, no units, a Quantity slot: want ErrPack, got %v", version, err)
		}
	}
}

func TestAV2PackWithAQuantitySlotAndUnitsLoadsAndTakesItsUnitsFromThePack(t *testing.T) {
	view, err := understanding.NewPackView(withSchema(t, packWith(t, []any{unit("XYZ", 0, "{major} XYZ")}), "2.0", false))
	if err != nil {
		t.Fatalf("a v2 pack with units was refused: %v", err)
	}
	g, err := understanding.NewGate(64<<10, view)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Admit(synthRaw(t, withUnit("XYZ")), session, corr); err != nil {
		t.Errorf("a unit the v2 pack declares was refused: %v", err)
	}
	if _, err := g.Admit(synthRaw(t, withUnit("USD")), session, corr); err == nil {
		t.Error("a unit the v2 pack does not declare was admitted: the v2 pack has no fallback")
	}
}

func TestAV2PackWithNoQuantitySlotNeedsNoUnits(t *testing.T) {
	if _, err := understanding.NewPackView(withSchema(t, packWith(t, nil), "2.0", true)); err != nil {
		t.Errorf("a v2 pack with no Quantity slot was refused for having no units: %v", err)
	}
}

func TestAV1PackWithNoUnitsKeepsTheTransitionalCheck(t *testing.T) { // the fallback is for pack.v1 only
	view, err := understanding.NewPackView(withSchema(t, packWith(t, nil), "1.0", false))
	if err != nil {
		t.Fatalf("a v1 pack with no units was refused: %v", err)
	}
	g, err := understanding.NewGate(64<<10, view)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Admit(synthRaw(t, withUnit(string(contracts.MoneyV1CurrencyCodeNGN))), session, corr); err != nil {
		t.Errorf("a v1 pack's transitional check refused a currency of the money contract: %v", err)
	}
}

func TestASchemaVersionOffItsShapeIsRefused(t *testing.T) {
	for _, version := range []string{"two", "2", "2.x", "-1.0"} {
		if _, err := understanding.NewPackView(withSchema(t, packWith(t, nil), version, false)); !errors.Is(err, understanding.ErrPack) {
			t.Errorf("schema_version %q: want ErrPack, got %v", version, err)
		}
	}
}
