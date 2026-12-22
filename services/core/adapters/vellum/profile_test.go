package vellum_test

// SYNTHETIC. GW1 (A1396, A1359; REQ-CTX-001, REQ-CTX-004; INV-14, INV-19): the binding serves the pack's evidence read. Every field a pack's descriptor gives for the "profile" entity is a field the
// binding reads, under the fact of the same name and with every value the descriptor lists, so the sealed evidence carries what the pack's mapping reads and nothing is guessed.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestTheProfileEntityServesEveryFieldAPackDescriptorGivesForIt(t *testing.T) {
	raw, err := os.ReadFile("binding.json")
	if err != nil {
		t.Fatal(err)
	}
	var b struct {
		Entities map[string]struct {
			Fields map[string]struct {
				Fact   string            `json:"fact"`
				Values map[string]string `json:"values"`
				Text   bool              `json:"text"`
			} `json:"fields"`
		} `json:"entities"`
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", "..", "packs", "*_v1.json"))
	seen := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var p struct {
			Descriptors []struct {
				Entity string `json:"entity"`
				Fields map[string]struct {
					Type   string   `json:"type"`
					Values []string `json:"values"`
				} `json:"fields"`
			} `json:"evidence_descriptors"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			t.Fatal(err)
		}
		for _, d := range p.Descriptors {
			if d.Entity != "profile" {
				continue
			}
			seen++
			names := make([]string, 0, len(d.Fields))
			for n := range d.Fields {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				if n == "id" {
					continue
				}
				got, ok := b.Entities["profile"].Fields[n]
				if !ok || got.Fact != n {
					t.Errorf("field %q of the descriptor is not read by the binding under the fact of that name: %+v", n, got)
					continue
				}
				if d.Fields[n].Type == "String" && !got.Text { // A1377: a text member is the fact's own text, not a list of values
					t.Errorf("field %q is text in the descriptor and is not read as text by the binding", n)
				}
				for _, v := range d.Fields[n].Values {
					if got.Values[v] != v {
						t.Errorf("field %q: the value %q is not carried through unchanged", n, v)
					}
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no pack has a descriptor for the entity")
	}
}
