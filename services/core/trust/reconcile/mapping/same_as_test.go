package mapping_test

// A2313 (OD-P-327; REQ-RES-004, REQ-RES-001; INV-19, INV-21, AGENT-16): the Boolean quantifier gains one closed member, `same_as`: the field is set only when exactly one element of the list matches the
// field's own `where`, exactly one matches the `where` of `same_as`, and every member `same_as` names is present in both, of the kind it names, and equal. Anything else leaves the field UNSET, never false:
// a compensation that is smaller, larger, in another unit, split, or of an unknown amount is not a confirmed one. SYNTHETIC data only.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

// comparedWords is testdata/same_as.json: the source's and the pack's own words for the two elements that are compared (SYNTHETIC).
type comparedWords struct {
	Entity   string   `json:"entity"`
	Source   string   `json:"source"`
	Field    string   `json:"field"`    // the rule set's Boolean field
	List     string   `json:"list"`     // the payload list
	Kind     string   `json:"kind"`     // the member that says what an element is
	Status   string   `json:"status"`   // the member that says how it stands
	Return   string   `json:"return"`   // the kind of the compared element
	Original string   `json:"original"` // the kind of the element it is compared with
	Posted   string   `json:"posted"`
	Undone   string   `json:"undone"`
	Pending  string   `json:"pending"`
	Amount   string   `json:"amount"`
	Unit     string   `json:"unit"`
	Units    []string `json:"units"` // two units, and the first in another case
}

var words = func() (w comparedWords) {
	raw, err := os.ReadFile(filepath.Join("testdata", "same_as.json"))
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw, &w); err != nil || len(w.Units) != 3 {
		panic("testdata/same_as.json does not hold the words")
	}
	return w
}()

func sameAs() map[string]any {
	return map[string]any{"where": map[string]any{words.Kind: words.Original}, "fields": map[string]any{words.Amount: "integer", words.Unit: "string"}}
}

// comparedRow puts a row with the fields in place of the shipped ones of the same entity.
func comparedRow(fields map[string]any) func(m map[string]any) {
	return func(m map[string]any) {
		rows := slices.DeleteFunc(rowsOf(m), func(r any) bool { return r.(map[string]any)["entity"] == words.Entity })
		m["rows"] = append(rows, map[string]any{"entity": words.Entity, "source": words.Source, "fields": fields})
	}
}

func comparedField() map[string]any {
	return linkedField(map[string]any{"where": map[string]any{words.Kind: words.Return, words.Status: words.Posted}, "same_as": sameAs()})
}

// sized is an entry with its amount as the store gives it, a json.Number; a nil member is left out.
func sized(kind, status string, amount, unit any) map[string]any {
	e := entry(kind, status)
	for k, v := range map[string]any{words.Amount: amount, words.Unit: unit} {
		if e[k] = v; v == nil {
			delete(e, k)
		}
	}
	return e
}

func agreed(t *testing.T, m *mapping.Mapping, payload map[string]any) bool {
	t.Helper()
	rows, err := m.Rows(words.Source, payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Entity != words.Entity {
			continue
		}
		v, set := r.Fields[words.Field]
		if set && (v.Kind != predicate.KindBoolean || !v.B) {
			t.Fatalf("the field is %+v; it is true or unset, never false (INV-19)", v)
		}
		return set
	}
	t.Fatal("no row of the entity")
	return false
}

func TestA2313AComparedFieldIsSetOnlyWhenTheTwoElementsAgree(t *testing.T) {
	m, err := loadWith(t, comparedRow(comparedField()))
	if err != nil {
		t.Fatalf("the compared form did not load: %v", err)
	}
	n := func(s string) json.Number { return json.Number(s) }
	back := func(amount, unit any) map[string]any { return sized(words.Return, words.Posted, amount, unit) }
	first := func(status string, amount, unit any) map[string]any {
		return sized(words.Original, status, amount, unit)
	}
	unit, another, lower := words.Units[0], words.Units[1], words.Units[2]
	original := first(words.Undone, n("250000"), unit)
	for name, c := range map[string]struct {
		payload map[string]any
		want    bool
	}{
		"the whole amount":                                  {entries(original, back(n("250000"), unit)), true},
		"the whole amount, listed first":                    {entries(back(n("250000"), unit), original), true},
		"the whole amount of an original that still stands": {entries(first(words.Posted, n("250000"), unit), back(n("250000"), unit)), true},
		"beyond what a float holds":                         {entries(first(words.Undone, n("9007199254740993"), unit), back(n("9007199254740993"), unit)), true},
		"one apart beyond what a float holds":               {entries(first(words.Undone, n("9007199254740993"), unit), back(n("9007199254740992"), unit)), false},
		"smaller":                                           {entries(original, back(n("249999"), unit)), false},
		"larger":                                            {entries(original, back(n("250001"), unit)), false},
		"a fee only":                                        {entries(original, back(n("5000"), unit)), false},
		"another unit":                                      {entries(original, back(n("250000"), another)), false},
		"the unit in another case":                          {entries(original, back(n("250000"), lower)), false},
		"no amount":                                         {entries(original, back(nil, unit)), false},
		"no unit":                                           {entries(original, back(n("250000"), nil)), false},
		"no amount on the original":                         {entries(first(words.Undone, nil, unit), back(n("250000"), unit)), false},
		"no amount on either":                               {entries(first(words.Undone, nil, unit), back(nil, unit)), false},
		"no unit on either":                                 {entries(first(words.Undone, n("250000"), nil), back(n("250000"), nil)), false},
		"an empty unit on both":                             {entries(first(words.Undone, n("250000"), ""), back(n("250000"), "")), false},
		"zero on both":                                      {entries(first(words.Undone, n("0"), unit), back(n("0"), unit)), false},
		"negative on both":                                  {entries(first(words.Undone, n("-250000"), unit), back(n("-250000"), unit)), false},
		"a fraction on both":                                {entries(first(words.Undone, n("2500.5"), unit), back(n("2500.5"), unit)), false},
		"an exponent on both":                               {entries(first(words.Undone, n("25e4"), unit), back(n("25e4"), unit)), false},
		"beyond 64 bits on both":                            {entries(first(words.Undone, n("99999999999999999999"), unit), back(n("99999999999999999999"), unit)), false},
		"text on both":                                      {entries(first(words.Undone, "UNKNOWN", unit), back("UNKNOWN", unit)), false},
		"two halves of the amount":                          {entries(original, back(n("125000"), unit), back(n("125000"), unit)), false},
		"the whole amount and a further part":               {entries(original, back(n("250000"), unit), back(n("5000"), unit)), false},
		"the whole amount twice":                            {entries(original, back(n("250000"), unit), back(n("250000"), unit)), false},
		"two originals":                                     {entries(original, original, back(n("250000"), unit)), false},
		"no original":                                       {entries(back(n("250000"), unit)), false},
		"not posted yet":                                    {entries(original, sized(words.Return, words.Pending, n("250000"), unit)), false},
		"nothing sent back":                                 {entries(original), false},
	} {
		if got := agreed(t, m, c.payload); got != c.want {
			t.Errorf("%s: set %v, want %v", name, got, c.want)
		}
	}
	raw, err := json.Marshal(entries(original, back(n("250000"), unit)))
	if err != nil {
		t.Fatal(err)
	}
	var rounded map[string]any
	if err := json.Unmarshal(raw, &rounded); err != nil { // decoded without UseNumber: the amounts may have been rounded, so they are not known
		t.Fatal(err)
	}
	if agreed(t, m, rounded) {
		t.Error("amounts that may have been rounded set the field")
	}
	itself := sameAs()
	itself["where"] = map[string]any{words.Kind: words.Return}
	if m, err := loadWith(t, comparedRow(linkedField(map[string]any{"same_as": itself}))); err != nil || agreed(t, m, entries(back(n("250000"), unit))) {
		t.Errorf("an element compared with itself set the field (load: %v)", err)
	}
	unreadable := entries(original, back(n("250000"), unit))
	unreadable[words.List] = append(unreadable[words.List].([]any), "not an object")
	if agreed(t, m, unreadable) {
		t.Error("a list with an element nobody can read set the field: that element may be a further part")
	}
}

func TestA2313AComparedFormThatIsNotWholeIsRefusedAtLoad(t *testing.T) {
	with := func(v any) func(m map[string]any) { return comparedRow(linkedField(map[string]any{"same_as": v})) }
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
		"a where with an empty value": with(part("where", map[string]any{words.Kind: ""})),
		"a where with an empty name":  with(part("where", map[string]any{"": words.Original})),
		"no fields":                   with(part("fields", nil)),
		"empty fields":                with(part("fields", map[string]any{})),
		"a field with an empty name":  with(part("fields", map[string]any{"": "integer"})),
		"a kind that is not one":      with(part("fields", map[string]any{words.Amount: "number"})),
		"an empty object":             with(map[string]any{}),
		"an unknown member":           with(part("tolerance", 1)),
		"on a quantified enum field":  comparedRow(map[string]any{"state": map[string]any{"any_of": words.List, "where": map[string]any{words.Kind: words.Return}, "value": words.Posted, "same_as": sameAs()}}),
		"on a lookup":                 comparedRow(map[string]any{"state": map[string]any{"path": "s", "map": map[string]any{"a": words.Posted}, "same_as": sameAs()}}),
		"on a field of a list's rows": func(m map[string]any) {
			firstRowFor(m, "case")["fields"].(map[string]any)["id"].(map[string]any)["same_as"] = sameAs()
		},
	} {
		if _, err := loadWith(t, change); err == nil {
			t.Errorf("%s: the mapping loaded", name)
		}
	}
}
