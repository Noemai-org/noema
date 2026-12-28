package mapping_test

// A826 (ruling relayed; REQ-RES-001, REQ-RES-004; INV-19, INV-21, AGENT-16): the mapping grammar gains one closed form for a Boolean field of the rule set, the quantifier with a
// `bool_value` (any_of, where, bool_value). If some element of the payload list has every listed field equal, the field is that boolean; otherwise it is UNSET, never false (absence is never a
// negative fact, INV-19). An enum field keeps its `value`; a Boolean field takes `bool_value` and nothing else; a Boolean field has no lookup form.

import (
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

// quantified is the entity whose Boolean field these tests read; the rule set gives it no other row to compare with.
const quantified = "reversal"

func reversalRow(fields map[string]any) func(m map[string]any) {
	return func(m map[string]any) {
		rows := slices.DeleteFunc(rowsOf(m), func(r any) bool { return r.(map[string]any)["entity"] == quantified }) // the shipped file may carry its own row of this entity; the test's stands for it
		m["rows"] = append(rows, map[string]any{"entity": quantified, "source": ledger, "fields": fields})
	}
}

func linkedField(extra map[string]any) map[string]any {
	f := map[string]any{"any_of": "entries", "where": map[string]any{"entry_type": "REVERSAL"}, "bool_value": true}
	for k, v := range extra {
		if v == nil {
			delete(f, k)
		} else {
			f[k] = v
		}
	}
	return map[string]any{"original_debit_linked": f}
}

func loadWith(t *testing.T, change func(m map[string]any)) (*mapping.Mapping, error) {
	t.Helper()
	return mapping.Parse(edit(t, change), ruleSet(t), sources(t), expected, limits, mapping.WithScope(packScope(t)))
}

func TestABooleanFieldIsTrueWhenSomeElementMatchesAndUnsetOtherwise(t *testing.T) {
	m, err := loadWith(t, reversalRow(linkedField(nil)))
	if err != nil {
		t.Fatalf("a boolean quantifier did not load: %v", err)
	}
	rows, err := m.Rows(ledger, entries(entry("DEBIT", "POSTED"), entry("REVERSAL", "POSTED")))
	if err != nil {
		t.Fatal(err)
	}
	var got predicate.Value
	var set bool
	for _, r := range rows {
		if r.Entity == "reversal" {
			got, set = r.Fields["original_debit_linked"]
		}
	}
	if !set || got.Kind != predicate.KindBoolean || !got.B {
		t.Fatalf("the field is %+v (set %v); want Boolean true", got, set)
	}
	rows, _ = m.Rows(ledger, entries(entry("DEBIT", "POSTED")))
	for _, r := range rows {
		if _, set := r.Fields["original_debit_linked"]; r.Entity == "reversal" && set {
			t.Fatal("no REVERSAL entry set the field: absence is never false (INV-19)")
		}
	}
}

func TestABooleanFormThatIsNotWholeIsRefusedAtLoad(t *testing.T) {
	for name, change := range map[string]func(m map[string]any){
		"a boolean field with no bool_value":  reversalRow(linkedField(map[string]any{"bool_value": nil})),
		"a boolean field with an enum value":  reversalRow(linkedField(map[string]any{"value": "POSTED"})),
		"a boolean field with a lookup":       reversalRow(map[string]any{"original_debit_linked": map[string]any{"path": "x", "map": map[string]any{"a": "b"}}}),
		"a bool_value that is not a boolean":  reversalRow(linkedField(map[string]any{"bool_value": "true"})),
		"a boolean field with an empty where": reversalRow(linkedField(map[string]any{"where": map[string]any{}})),
		"a boolean field with no any_of":      reversalRow(linkedField(map[string]any{"any_of": nil})),
		"a bool_value on an enum field":       reversalRow(map[string]any{"state": map[string]any{"any_of": "entries", "where": map[string]any{"entry_type": "REVERSAL"}, "value": "POSTED", "bool_value": true}}),
		"a bool_value on a lookup":            reversalRow(map[string]any{"state": map[string]any{"path": "s", "map": map[string]any{"a": "POSTED"}, "bool_value": true}}),
		"a boolean field of a list entity row": func(m map[string]any) {
			firstRowFor(m, "case")["fields"].(map[string]any)["id"] = linkedField(nil)["original_debit_linked"]
		},
	} {
		if _, err := loadWith(t, change); err == nil {
			t.Errorf("%s: the mapping loaded", name)
		}
	}
}
