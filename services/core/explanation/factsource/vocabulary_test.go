package factsource_test

// SYNTHETIC. A1151 (EXP-07): the explainer's fact kinds and suffix word are pack data. A pack that lacks them, or the units or formats they need, gets no Config and the gap is named.
// REQ-EXP-002, REQ-TST-006; INV-13, INV-14, AGENT-04, AGENT-16.

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func vocabulary(edit func(map[string]any)) []byte {
	kind := func(id, grouping string) map[string]any { return map[string]any{"id": id, "grouping": grouping} }
	amount := kind("order.total", "subject.amount")
	amount["unit_ref"] = "XTS"
	doc := map[string]any{"schema_version": "2.0", "pack_id": "zz", "label": "SYNTHETIC",
		"fact_kinds":             []any{amount, kind("order.holder", "subject.identifier_suffix"), kind("order.placed", "subject.time")},
		"identifier_suffix_word": map[string]any{"en": "ending", "en-NG": "wey end"}}
	if edit != nil {
		edit(doc)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return raw
}

func packData(t *testing.T, raw []byte) factsource.PackData {
	t.Helper()
	var units []contracts.PackV3UnitsItem
	var formats []contracts.PackV3LocaleFormatsItem
	if err := json.Unmarshal([]byte(`[{"code":"XTS","minor_exponent":2,"display_patterns":["XTS {major}.{minor}","XTS {major}"]},{"code":"XXX","minor_exponent":0,"display_patterns":["XXX {major}"]}]`), &units); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`[{"locale":"en","number":"#,###","date":"D MMM YYYY","time":"HH:mm"}]`), &formats); err != nil {
		t.Fatal(err)
	}
	return factsource.PackData{PackID: "zz", Vocabulary: raw, Units: units, LocaleFormats: formats, Zone: time.UTC}
}

func gap(t *testing.T, err error) string {
	t.Helper()
	var g *factsource.GapError
	if !errors.As(err, &g) || !errors.Is(err, factsource.ErrConfig) {
		t.Fatalf("not a named gap: %v", err)
	}
	return g.Gap
}

func TestAWholeConfigComesFromThePacksData(t *testing.T) {
	c, err := factsource.ConfigFromPack("en-NG", packData(t, vocabulary(nil)))
	if err != nil {
		t.Fatal(err)
	}
	want := factsource.Kinds{Amount: "order.total", Suffix: "order.holder", Time: "order.placed"}
	if c.Kinds != want || c.Formats.Suffix != "wey end {digits}" {
		t.Fatalf("kinds %+v suffix %q", c.Kinds, c.Formats.Suffix)
	}
	if _, only := c.Units["XTS"]; !only || len(c.Units) != 1 {
		t.Fatalf("only the unit the amount names: %v", c.Units)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestALocaleTakesItsOwnWordElseItsLanguagesElseNone(t *testing.T) {
	c, err := factsource.ConfigFromPack("en-GH", packData(t, vocabulary(nil)))
	if err != nil || c.Formats.Suffix != "ending {digits}" {
		t.Fatalf("%q %v", c.Formats.Suffix, err)
	}
	d := packData(t, vocabulary(func(m map[string]any) { m["identifier_suffix_word"] = map[string]any{"yo": "x"} }))
	_, err = factsource.ConfigFromPack("en-NG", d)
	if g := gap(t, err); g != factsource.GapSuffixWord {
		t.Fatal(g)
	}
}

func TestAPackThatLacksAPartIsRefusedAndTheGapIsNamed(t *testing.T) {
	for want, edit := range map[string]func(*factsource.PackData){
		factsource.GapVocabulary:    func(d *factsource.PackData) { d.Vocabulary = nil },
		factsource.GapUnits:         func(d *factsource.PackData) { d.Units = nil },
		factsource.GapLocaleFormats: func(d *factsource.PackData) { d.LocaleFormats = nil },
	} {
		d := packData(t, vocabulary(nil))
		edit(&d)
		_, err := factsource.ConfigFromPack("en-NG", d)
		if g := gap(t, err); g != want {
			t.Errorf("gap %q, want %q", g, want)
		}
	}
}

func TestAVocabularyOutsideItsClosedShapeIsRefused(t *testing.T) {
	kinds := func(m map[string]any) []any { return m["fact_kinds"].([]any) }
	first := func(m map[string]any) map[string]any { return kinds(m)[0].(map[string]any) }
	second := func(m map[string]any) map[string]any { return kinds(m)[1].(map[string]any) }
	for name, edit := range map[string]func(map[string]any){
		"an unknown member":           func(m map[string]any) { m["note"] = "x" },
		"an unknown member of a kind": func(m map[string]any) { first(m)["label"] = "x" },
		"another pack's":              func(m map[string]any) { m["pack_id"] = "yy" },
		"not labelled synthetic":      func(m map[string]any) { m["label"] = "LIVE" },
		"an unknown grouping":         func(m map[string]any) { second(m)["grouping"] = "subject.name" },
		"a grouping twice":            func(m map[string]any) { second(m)["grouping"] = "subject.time" },
		"one id twice":                func(m map[string]any) { second(m)["id"] = "order_total" },
		"a place missing":             func(m map[string]any) { m["fact_kinds"] = kinds(m)[:2] },
		"a fact about a work item": func(m map[string]any) {
			m["fact_kinds"] = append(kinds(m), map[string]any{"id": "ticket.ref", "grouping": "case.reference"})
		},
		"version 1":                 func(m map[string]any) { m["schema_version"] = "1.0" },
		"an amount with no unit":    func(m map[string]any) { delete(first(m), "unit_ref") },
		"a unit the pack lacks":     func(m map[string]any) { first(m)["unit_ref"] = "ZZZ" },
		"a unit on another kind":    func(m map[string]any) { second(m)["unit_ref"] = "XTS" },
		"a word with a figure":      func(m map[string]any) { m["identifier_suffix_word"] = map[string]any{"en": "ending 12"} },
		"a word with a placeholder": func(m map[string]any) { m["identifier_suffix_word"] = map[string]any{"en": "{digits}"} },
		"an empty word":             func(m map[string]any) { m["identifier_suffix_word"] = map[string]any{"en": " "} },
	} {
		if _, err := factsource.ConfigFromPack("en", packData(t, vocabulary(edit))); !errors.Is(err, factsource.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A pack with no money declares no amount kind: it needs no unit, and no amount fact is made or reported unknown.
func TestAPackWithNoAmountNeedsNoUnitAndMakesNoAmountFact(t *testing.T) {
	d := packData(t, vocabulary(func(m map[string]any) { m["fact_kinds"] = m["fact_kinds"].([]any)[1:] }))
	d.Units = nil
	c, err := factsource.ConfigFromPack("en", d)
	if err != nil {
		t.Fatal(err)
	}
	facts, unknowns := factsource.MovementFacts(c, movement(), asOf, "records")
	if got := values(facts); len(unknowns) != 0 || len(got) != 2 || got["order.holder"] != "ending 4321" || got["order.placed"] == "" {
		t.Fatalf("facts %v unknowns %+v", got, unknowns)
	}
	p := movement()
	p.Status = contracts.EnumsV1FactStatusUNKNOWN
	if _, unknowns = factsource.MovementFacts(c, p, asOf, "records"); len(unknowns) != 2 {
		t.Fatalf("unknowns %+v", unknowns)
	}
}
