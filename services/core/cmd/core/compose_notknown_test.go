package main

// EVD-07 (REQ-CTX-002, REQ-CAP-006; INV-19, INV-31): a sealed item that is not KNOWN supports no value. The amount of a remedy and the text a write applies are read from a KNOWN item only: a
// payload that arrived with an answer the source did not call final and whole is on the Record and is not a fact. Every payload is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/lattice"
)

var notKnown = []contracts.EnumsV1FactStatus{"", contracts.EnumsV1FactStatusUNKNOWN, contracts.EnumsV1FactStatusUNAVAILABLE, contracts.EnumsV1FactStatusUNAUTHORIZED,
	contracts.EnumsV1FactStatusSTALE, "CERTAIN"}

func TestAnItemThatIsNotKnownGivesNoOriginalMagnitude(t *testing.T) {
	r := originalReader{unit: "U", where: lattice.Original{Source: "x.src.one", List: "rows", Field: "size", Where: []lattice.Condition{{Field: "kind", Equals: "A"}}},
		payloads: fixedPayloads{"evi_1": {"rows": []any{map[string]any{"kind": "A", "size": json.Number("5")}}}}}
	of := func(s contracts.EnumsV1FactStatus) bool {
		m, err := r.OriginalOf(context.Background(), "ten_aa", []layer.Item{{EvidenceID: "evi_1", Source: "x.src.one", Status: s}})
		if err != nil {
			t.Fatal(err)
		}
		return m != nil
	}
	if !of(contracts.EnumsV1FactStatusKNOWN) {
		t.Error("a KNOWN item gives no magnitude")
	}
	for _, s := range notKnown {
		if of(s) {
			t.Errorf("an item that is %q gave a magnitude", s)
		}
	}
}

func TestAnItemThatIsNotKnownGivesNoSealedFact(t *testing.T) {
	r, err := newSealedFactsReader(map[string][]byte{"s.json": []byte(sealedDecl)}, fixedPayloads{"evi_1": {"pending": "a@example.test"}, "evi_2": {"pending": "b@example.test"}})
	if err != nil || r == nil {
		t.Fatalf("reader %v, %v", r, err)
	}
	of := func(items ...layer.Item) bool {
		got, err := r.SealedFactsOf(context.Background(), "ten_1", items)
		if err != nil {
			t.Fatal(err)
		}
		return got != nil
	}
	item := layer.Item{EvidenceID: "evi_1", Source: "x.src.one", Status: contracts.EnumsV1FactStatusKNOWN}
	if !of(item) {
		t.Error("a KNOWN item gives no fact")
	}
	for _, s := range notKnown {
		one := item
		one.Status = s
		if of(one) {
			t.Errorf("an item that is %q gave a fact", s)
		}
		if of(item, layer.Item{EvidenceID: "evi_2", Source: "x.src.one", Status: s}) {
			t.Errorf("two items of one source, one %q, gave a fact", s)
		}
	}
}
