package main

// The sealed original's magnitude (GW1, A1320; OD-GW1-AMOUNT; INV-31, INV-02, INV-14): the amount of a remedy comes only from the sealed payload, at the place the pack declares, as a whole
// number of at least one, and from exactly one element. Every payload is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/lattice"
)

type fixedPayloads map[string]map[string]any

func (f fixedPayloads) Payload(_ context.Context, _ string, it layer.Item) (map[string]any, error) {
	return f[it.EvidenceID], nil
}

func TestTheSealedOriginalsMagnitudeIsReadWherethePackSaysAndNowhereElse(t *testing.T) {
	dir := psrcCopy(t)
	p, err := packload.Load(dir, psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	num := func(s string) json.Number { return json.Number(s) }
	var decl lattice.Original
	for _, raw := range p.Limits {
		if tbl, err := lattice.Load(raw); err == nil {
			decl, _ = tbl.Original()
		}
	}
	if len(decl.Where) == 0 {
		t.Fatal("the pack declares no original")
	}
	const original, notOriginal = "ORIGINAL_KIND", "OTHER_KIND"
	entry := func(kind string, amount any) map[string]any { // the pack's own condition and field, spelled by the declaration
		e := map[string]any{decl.Where[0].Field: notOriginal, decl.Field: amount}
		if kind == original {
			e[decl.Where[0].Field] = decl.Where[0].Equals
		}
		return e
	}
	src, list := decl.Source, decl.List
	item := layer.Item{EvidenceID: "evi_1", Source: src}
	other := layer.Item{EvidenceID: "evi_2", Source: "x.src.other"}
	cases := []struct {
		name     string
		payloads fixedPayloads
		items    []layer.Item
		want     int64 // 0: none
	}{
		{"one original gives its amount", fixedPayloads{"evi_1": {list: []any{entry(original, num("250000"))}}}, []layer.Item{item}, 250000},
		{"another kind beside it is not the original", fixedPayloads{"evi_1": {list: []any{entry(notOriginal, num("9")), entry(original, num("250000"))}}}, []layer.Item{item}, 250000},
		{"two originals choose nothing", fixedPayloads{"evi_1": {list: []any{entry(original, num("1")), entry(original, num("2"))}}}, []layer.Item{item}, 0},
		{"no original gives none", fixedPayloads{"evi_1": {list: []any{}}}, []layer.Item{item}, 0},
		{"a fraction is no magnitude", fixedPayloads{"evi_1": {list: []any{entry(original, num("2.5"))}}}, []layer.Item{item}, 0},
		{"zero is no magnitude", fixedPayloads{"evi_1": {list: []any{entry(original, num("0"))}}}, []layer.Item{item}, 0},
		{"a float is no magnitude", fixedPayloads{"evi_1": {list: []any{entry(original, 250000.0)}}}, []layer.Item{item}, 0},
		{"another source is not read", fixedPayloads{"evi_2": {list: []any{entry(original, num("5"))}}}, []layer.Item{other}, 0},
	}
	for _, c := range cases {
		r := newOriginalReader(p.Limits, c.payloads)
		if r == nil {
			t.Fatalf("%s: the pack declares the original and the reader is not built", c.name)
		}
		m, err := r.OriginalOf(context.Background(), "ten_aa", c.items)
		got := int64(0)
		if m != nil {
			got = m.Value
			if m.Unit == "" {
				t.Errorf("%s: no unit", c.name)
			}
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %d, %v; want %d", c.name, got, err, c.want)
		}
	}
	if newOriginalReader(map[string][]byte{}, fixedPayloads{}) != nil {
		t.Error("a pack that declares nothing gives a reader")
	}
}
