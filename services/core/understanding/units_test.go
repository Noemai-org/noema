package understanding_test

// N18 consumer slice (rulings A905, A909, A922, A936; INV-14, AGENT-04; REQ-INT-001): the gate's unit of a Quantity slot comes from the `units[]` of the loaded pack (pack.v2),
// not from the money contract's currency list. A pack that declares units is the only source of what a unit is; a pack that declares none keeps the transitional check of #1204
// (a point for the Architect). SYNTHETIC data.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
)

func unit(code string, exp int, patterns ...string) map[string]any {
	ps := make([]any, len(patterns))
	for i, p := range patterns {
		ps[i] = p
	}
	return map[string]any{"code": code, "minor_exponent": exp, "display_patterns": ps}
}

// packWith is a minimal synthetic pack whose one node matches base(); units, when not nil, is the pack's `units[]`.
func packWith(t *testing.T, units any) []byte {
	t.Helper()
	m := map[string]any{
		"pack_id": "synth", "pack_version": "1.0.0",
		"outcome_definitions": []any{map[string]any{"outcome_id": "synth.outcome.explained"}, map[string]any{"outcome_id": "synth.outcome.escalated"}},
		"intent_nodes": []any{map[string]any{
			"node_id": "synth.records.exception.investigate", "pack": "synth", "pack_version": "1.0.0",
			"outcome_definitions": []any{"synth.outcome.explained", "synth.outcome.escalated"},
			"slots": []any{
				map[string]any{"name": "transaction", "type": "Resource"}, map[string]any{"name": "amount", "type": "Quantity"},
				map[string]any{"name": "counterparty", "type": "Party"}, map[string]any{"name": "when", "type": "TimeRef"},
				map[string]any{"name": "question_type", "type": "Reference"},
			},
		}},
	}
	if units != nil {
		m["units"] = units
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func gateFor(t *testing.T, units any) *understanding.Gate {
	t.Helper()
	view, err := understanding.NewPackView(packWith(t, units))
	if err != nil {
		t.Fatalf("the pack view: %v", err)
	}
	g, err := understanding.NewGate(64<<10, view)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// synthRaw is raw() for the synthetic pack of packWith: the proposal names that pack and its one node and outcome, so no other pack's ids are in this file.
func synthRaw(t *testing.T, mutate func(m map[string]any)) []byte {
	return raw(t, func(m map[string]any) {
		m["pack"] = map[string]any{"pack_id": "synth", "pack_version": "1.0.0"}
		m["intent_node"] = "synth.records.exception.investigate"
		m["desired_outcome_refs"] = []any{"synth.outcome.explained"}
		if mutate != nil {
			mutate(m)
		}
	})
}

func withUnit(code string) func(m map[string]any) {
	return func(m map[string]any) { m["slots"].(map[string]any)["amount"].(map[string]any)["unit"] = code }
}

func TestAUnitTheLoadedPackDeclaresIsAcceptedWhateverTheCode(t *testing.T) { // N18: nothing about the code is in the core
	g := gateFor(t, []any{unit("XYZ", 0, "{major} XYZ"), unit("synth.unit.points", 0, "{major} pts")})
	for _, code := range []string{"XYZ", "synth.unit.points"} {
		if _, err := g.Admit(synthRaw(t, withUnit(code)), session, corr); err != nil {
			t.Errorf("a unit the pack declares (%s) was refused: %v", code, err)
		}
	}
}

func TestAUnitThePackDoesNotDeclareIsRefusedWhenThePackDeclaresUnits(t *testing.T) { // the pack is the only source (A905): no currency list, no pattern fallback
	g := gateFor(t, []any{unit("XYZ", 0, "{major} XYZ")})
	for _, code := range []string{"QTZ", "USD", "synth.unit.stars", "xyz"} {
		_, err := g.Admit(synthRaw(t, withUnit(code)), session, corr)
		if err == nil {
			t.Errorf("a unit the pack does not declare (%s) was admitted", code)
			continue
		}
		if !has(reasons(t, err), understanding.ReasonSlotInvalid) {
			t.Errorf("%s: reasons %v, want %s", code, reasons(t, err), understanding.ReasonSlotInvalid)
		}
	}
}

func TestAPackWithoutUnitsKeepsTheTransitionalCheck(t *testing.T) { // not ruled: the real pack carries no units until it moves to pack.v2 (a point for the Architect)
	g := gateFor(t, nil)
	if _, err := g.Admit(synthRaw(t, nil), session, corr); err != nil {
		t.Errorf("a pack without units refused the unit it accepted before: %v", err)
	}
	if _, err := g.Admit(synthRaw(t, withUnit("USD")), session, corr); err == nil {
		t.Error("a pack without units admitted a unit the money contract does not list")
	}
}

func TestThePackViewRefusesUnitsThatAreOffTheContract(t *testing.T) { // the same bounds as pack.v2 (A905, A922): the view never trusts what the schema would refuse
	cases := map[string]any{
		"an empty list":               []any{},
		"not a list":                  map[string]any{"code": "QTZ"},
		"a repeated code":             []any{unit("QTZ", 2, "{major}.{minor} QTZ"), unit("QTZ", 2, "{major}.{minor} QTZ")},
		"a lower-case code":           []any{unit("qtz", 2, "x")},
		"a code of two letters":       []any{unit("NG", 2, "x")},
		"a pack unit id off its form": []any{unit("synth.points", 0, "x")},
		"an exponent of ten":          []any{unit("QTZ", 10, "x")},
		"a negative exponent":         []any{unit("QTZ", -1, "x")},
		"a fractional exponent":       []any{map[string]any{"code": "QTZ", "minor_exponent": 2.5, "display_patterns": []any{"x"}}},
		"no patterns":                 []any{unit("QTZ", 2)},
		"nine patterns":               []any{unit("QTZ", 2, "a", "b", "c", "d", "e", "f", "g", "h", "i")},
		"a repeated pattern":          []any{unit("QTZ", 2, "a", "a")},
		"a pattern over 40":           []any{unit("QTZ", 2, "0123456789012345678901234567890123456789X")},
		"a pattern with a line break": []any{unit("QTZ", 2, "a\nb")},
		"a missing exponent":          []any{map[string]any{"code": "QTZ", "display_patterns": []any{"x"}}},
	}
	for name, units := range cases {
		if _, err := understanding.NewPackView(packWith(t, units)); !errors.Is(err, understanding.ErrPack) {
			t.Errorf("%s: want ErrPack, got %v", name, err)
		}
	}
}
