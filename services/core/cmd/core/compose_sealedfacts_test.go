package main

// The facts a pack declares from sealed evidence (GW1, A1377, N3; REQ-CAP-006, INV-02, INV-12, INV-14, AGENT-09): the text a write applies and its digest come only from the verified payload of
// the one sealed item of the declared source. Two items of that source, a payload without the member or one that is not text give none. Every value is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const sealedDecl = `{"label":"SYNTHETIC","source":"x.src.one","facts":[{"name":"pending_text","field":"pending","form":"text"},{"name":"pending_digest","field":"pending","form":"sha256_hex"}]}`

func TestTheSealedFactsAreReadFromTheOneItemOfTheDeclaredSourceAndNowhereElse(t *testing.T) {
	limits := map[string][]byte{"a/trust.json": []byte(`{"not":"a declaration"}`), "a/sealed.json": []byte(sealedDecl)}
	r, err := newSealedFactsReader(limits, fixedPayloads{
		"evi_1": {"pending": "a@example.test"}, "evi_2": {"pending": "b@example.test"}, "evi_3": {"other": "x"}, "evi_4": {"pending": 7},
	})
	if err != nil || r == nil {
		t.Fatalf("reader = %v, %v", r, err)
	}
	one := layer.Item{EvidenceID: "evi_1", Source: "x.src.one", Status: contracts.EnumsV1FactStatusKNOWN}
	sum := sha256.Sum256([]byte("a@example.test"))
	for name, c := range map[string]struct {
		items []layer.Item
		want  bool
	}{
		"one item":                 {[]layer.Item{one, {EvidenceID: "evi_2", Source: "x.src.other", Status: contracts.EnumsV1FactStatusKNOWN}}, true},
		"no item of the source":    {[]layer.Item{{EvidenceID: "evi_2", Source: "x.src.other", Status: contracts.EnumsV1FactStatusKNOWN}}, false},
		"two items of the source":  {[]layer.Item{one, {EvidenceID: "evi_2", Source: "x.src.one", Status: contracts.EnumsV1FactStatusKNOWN}}, false},
		"no member in the payload": {[]layer.Item{{EvidenceID: "evi_3", Source: "x.src.one", Status: contracts.EnumsV1FactStatusKNOWN}}, false},
		"a member that is no text": {[]layer.Item{{EvidenceID: "evi_4", Source: "x.src.one", Status: contracts.EnumsV1FactStatusKNOWN}}, false},
	} {
		got, err := r.SealedFactsOf(context.Background(), "ten_1", c.items)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !c.want {
			if got != nil {
				t.Errorf("%s: facts %v, want none", name, got)
			}
			continue
		}
		if got["pending_text"] != "a@example.test" || got["pending_digest"] != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: facts %v", name, got)
		}
	}
}

type failingPayloads struct{}

func (failingPayloads) Payload(context.Context, string, layer.Item) (map[string]any, error) {
	return nil, errors.New("boom")
}

func TestAPayloadThatCannotBeReadIsAnErrorAndAPackWithNoDeclarationHasNoReader(t *testing.T) {
	r, err := newSealedFactsReader(map[string][]byte{"s.json": []byte(sealedDecl)}, failingPayloads{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.SealedFactsOf(context.Background(), "ten_1", []layer.Item{{EvidenceID: "evi_1", Source: "x.src.one", Status: contracts.EnumsV1FactStatusKNOWN}}); err == nil {
		t.Fatal("a payload that cannot be read gave no error")
	}
	if r, err := newSealedFactsReader(map[string][]byte{"a.json": []byte(`{}`)}, fixedPayloads{}); r != nil || err != nil {
		t.Fatalf("no declaration: reader %v, err %v; want none", r, err)
	}
	if _, err := newSealedFactsReader(map[string][]byte{"a.json": []byte(sealedDecl), "b.json": []byte(sealedDecl)}, fixedPayloads{}); err == nil {
		t.Fatal("two declarations were accepted")
	}
}
