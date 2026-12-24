package main

// The sealed original's magnitude (GW1, A1320; OD-GW1-AMOUNT; INV-31, INV-02, INV-14): the amount of a remedy comes only from the sealed payload, at the place the pack declares, as a whole
// number of at least one, and from exactly one element. Every payload is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/intake"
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
		if decl.Watch != nil { // the pack declares the members that name the original write (A1342): the sealed element carries them
			e[decl.Watch.Key], e[decl.Watch.Correlation], e[decl.Watch.Capability], e[decl.Watch.Target] = "k1", "c1", "p1", "t1"
		}
		return e
	}
	src, list := decl.Source, decl.List
	item := layer.Item{EvidenceID: "evi_1", Source: src, Status: contracts.EnumsV1FactStatusKNOWN}
	other := layer.Item{EvidenceID: "evi_2", Source: "x.src.other", Status: contracts.EnumsV1FactStatusKNOWN}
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

// A1338 (INV-14, fail closed): where the pack declares the members that name the original write, the sealed element gives them whole or the original gives no magnitude; where it declares none, the
// magnitude carries no reference.
func TestTheSealedOriginalNamesItsWriteWherethePackDeclaresItWholeOrNotAtAll(t *testing.T) {
	decl := lattice.Original{Source: "s.src", List: "entries", Where: []lattice.Condition{{Field: "kind", Equals: "ORIG"}}, Field: "amt",
		Watch: &lattice.WatchFields{Key: "k", Correlation: "c", Capability: "p", Target: "t"}}
	elem := func(drop string) map[string]any {
		e := map[string]any{"kind": "ORIG", "amt": json.Number("250000"), "k": "key1", "c": "corr1", "p": "cap1", "t": "ref1"}
		delete(e, drop)
		return e
	}
	item := layer.Item{Source: "s.src", Status: contracts.EnumsV1FactStatusKNOWN}
	for _, c := range []struct {
		name    string
		decl    lattice.Original
		element map[string]any
		want    *intake.OriginalRef
		none    bool
	}{
		{"declared and whole", decl, elem(""), &intake.OriginalRef{Key: "key1", CorrelationID: "corr1", Capability: "cap1", TargetRef: "ref1"}, false},
		{"a declared member is missing", decl, elem("c"), nil, true},
		{"declared none", lattice.Original{Source: "s.src", List: "entries", Where: decl.Where, Field: "amt"}, elem(""), nil, false},
	} {
		r := originalReader{where: c.decl, unit: "ZZZ", payloads: fixedPayloads{"": {"entries": []any{c.element}}}}
		m, err := r.OriginalOf(context.Background(), "ten_aa", []layer.Item{item})
		switch {
		case err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.none && m != nil:
			t.Errorf("%s: a magnitude %+v was given", c.name, m)
		case !c.none && (m == nil || m.Value != 250000 || !reflect.DeepEqual(m.Ref, c.want)):
			t.Errorf("%s: %+v", c.name, m)
		}
	}
}
