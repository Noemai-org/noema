package mapping_test

// A2313 (OD-P-327; REQ-RES-004, REQ-RES-001; INV-19, INV-21, AGENT-16): the Boolean quantifier gains one closed member, `same_as`: the field is set only when exactly one element of the list matches the
// field's own `where`, exactly one matches the `where` of `same_as`, and every member `same_as` names is present in both, of the kind it names, and equal. Anything else leaves the field UNSET, never false:
// a compensation that is smaller, larger, in another unit, split, or of an unknown amount is not a confirmed one. SYNTHETIC data only.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

func sameAs() map[string]any {
	return map[string]any{"where": map[string]any{"entry_type": "DEBIT"}, "fields": map[string]any{"amount_minor": "integer", "currency": "string"}}
}

func comparedField() map[string]any {
	return linkedField(map[string]any{"where": map[string]any{"entry_type": "REVERSAL", "posting_status": "POSTED"}, "same_as": sameAs()})
}

// sized is an entry with its amount as the store gives it, a json.Number; a nil member is left out.
func sized(kind, status string, amount, currency any) map[string]any {
	e := entry(kind, status)
	for k, v := range map[string]any{"amount_minor": amount, "currency": currency} {
		if e[k] = v; v == nil {
			delete(e, k)
		}
	}
	return e
}

func linked(t *testing.T, m *mapping.Mapping, payload map[string]any) bool {
	t.Helper()
	rows, err := m.Rows(ledger, payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Entity != quantified {
			continue
		}
		v, set := r.Fields["original_debit_linked"]
		if set && (v.Kind != predicate.KindBoolean || !v.B) {
			t.Fatalf("the field is %+v; it is true or unset, never false (INV-19)", v)
		}
		return set
	}
	t.Fatal("no row of the entity")
	return false
}

func TestA2313AComparedFieldIsSetOnlyWhenTheTwoElementsAgree(t *testing.T) {
	m, err := loadWith(t, reversalRow(comparedField()))
	if err != nil {
		t.Fatalf("the compared form did not load: %v", err)
	}
	n := func(s string) json.Number { return json.Number(s) }
	debit := sized("DEBIT", "REVERSED", n("250000"), "NGN")
	back := func(amount, currency any) map[string]any { return sized("REVERSAL", "POSTED", amount, currency) }
	for name, c := range map[string]struct {
		payload map[string]any
		want    bool
	}{
		"the whole amount":                           {entries(debit, back(n("250000"), "NGN")), true},
		"the whole amount, listed first":             {entries(back(n("250000"), "NGN"), debit), true},
		"the whole amount of a debit still POSTED":   {entries(sized("DEBIT", "POSTED", n("250000"), "NGN"), back(n("250000"), "NGN")), true},
		"beyond what a float holds":                  {entries(sized("DEBIT", "REVERSED", n("9007199254740993"), "NGN"), back(n("9007199254740993"), "NGN")), true},
		"one apart beyond what a float holds":        {entries(sized("DEBIT", "REVERSED", n("9007199254740993"), "NGN"), back(n("9007199254740992"), "NGN")), false},
		"smaller":                                    {entries(debit, back(n("249999"), "NGN")), false},
		"larger":                                     {entries(debit, back(n("250001"), "NGN")), false},
		"a fee only":                                 {entries(debit, back(n("5000"), "NGN")), false},
		"another currency":                           {entries(debit, back(n("250000"), "USD")), false},
		"the currency in another case":               {entries(debit, back(n("250000"), "ngn")), false},
		"no amount":                                  {entries(debit, back(nil, "NGN")), false},
		"no currency":                                {entries(debit, back(n("250000"), nil)), false},
		"no amount on the original":                  {entries(sized("DEBIT", "REVERSED", nil, "NGN"), back(n("250000"), "NGN")), false},
		"no amount on either":                        {entries(sized("DEBIT", "REVERSED", nil, "NGN"), back(nil, "NGN")), false},
		"no currency on either":                      {entries(sized("DEBIT", "REVERSED", n("250000"), nil), back(n("250000"), nil)), false},
		"an empty currency on both":                  {entries(sized("DEBIT", "REVERSED", n("250000"), ""), back(n("250000"), "")), false},
		"zero on both":                               {entries(sized("DEBIT", "REVERSED", n("0"), "NGN"), back(n("0"), "NGN")), false},
		"negative on both":                           {entries(sized("DEBIT", "REVERSED", n("-250000"), "NGN"), back(n("-250000"), "NGN")), false},
		"a fraction on both":                         {entries(sized("DEBIT", "REVERSED", n("2500.5"), "NGN"), back(n("2500.5"), "NGN")), false},
		"an exponent on both":                        {entries(sized("DEBIT", "REVERSED", n("25e4"), "NGN"), back(n("25e4"), "NGN")), false},
		"beyond 64 bits on both":                     {entries(sized("DEBIT", "REVERSED", n("99999999999999999999"), "NGN"), back(n("99999999999999999999"), "NGN")), false},
		"text on both":                               {entries(sized("DEBIT", "REVERSED", "UNKNOWN", "NGN"), back("UNKNOWN", "NGN")), false},
		"a float on both, which may have been round": {entries(sized("DEBIT", "REVERSED", 250000.0, "NGN"), back(250000.0, "NGN")), false},
		"two halves of the amount":                   {entries(debit, back(n("125000"), "NGN"), back(n("125000"), "NGN")), false},
		"the whole amount and a further part":        {entries(debit, back(n("250000"), "NGN"), back(n("5000"), "NGN")), false},
		"the whole amount twice":                     {entries(debit, back(n("250000"), "NGN"), back(n("250000"), "NGN")), false},
		"two originals":                              {entries(debit, debit, back(n("250000"), "NGN")), false},
		"no original":                                {entries(back(n("250000"), "NGN")), false},
		"not posted yet":                             {entries(debit, sized("REVERSAL", "PENDING", n("250000"), "NGN")), false},
		"nothing sent back":                          {entries(debit), false},
	} {
		if got := linked(t, m, c.payload); got != c.want {
			t.Errorf("%s: set %v, want %v", name, got, c.want)
		}
	}
	unreadable := entries(debit, back(n("250000"), "NGN"))
	unreadable["entries"] = append(unreadable["entries"].([]any), "not an object")
	if linked(t, m, unreadable) {
		t.Error("a list with an element nobody can read set the field: that element may be a further part")
	}
}

func TestA2313AComparedFormThatIsNotWholeIsRefusedAtLoad(t *testing.T) {
	with := func(v any) func(m map[string]any) { return reversalRow(linkedField(map[string]any{"same_as": v})) }
	part := func(k string, v any) map[string]any {
		s := sameAs()
		if s[k] = v; v == nil {
			delete(s, k)
		}
		return s
	}
	if _, err := loadWith(t, with(sameAs())); err != nil {
		t.Fatalf("the whole form did not load: %v", err)
	}
	for name, change := range map[string]func(m map[string]any){
		"no where":                    with(part("where", nil)),
		"an empty where":              with(part("where", map[string]any{})),
		"a where with an empty value": with(part("where", map[string]any{"entry_type": ""})),
		"a where with an empty name":  with(part("where", map[string]any{"": "DEBIT"})),
		"no fields":                   with(part("fields", nil)),
		"empty fields":                with(part("fields", map[string]any{})),
		"a field with an empty name":  with(part("fields", map[string]any{"": "integer"})),
		"a kind that is not one":      with(part("fields", map[string]any{"amount_minor": "number"})),
		"an empty object":             with(map[string]any{}),
		"an unknown member":           with(part("tolerance", 1)),
		"on a quantified enum field":  reversalRow(map[string]any{"state": map[string]any{"any_of": "entries", "where": map[string]any{"entry_type": "REVERSAL"}, "value": "POSTED", "same_as": sameAs()}}),
		"on a lookup":                 reversalRow(map[string]any{"state": map[string]any{"path": "s", "map": map[string]any{"a": "POSTED"}, "same_as": sameAs()}}),
		"on a field of a list's rows": func(m map[string]any) {
			firstRowFor(m, "case")["fields"].(map[string]any)["id"].(map[string]any)["same_as"] = sameAs()
		},
	} {
		if _, err := loadWith(t, change); err == nil {
			t.Errorf("%s: the mapping loaded", name)
		}
	}
}
