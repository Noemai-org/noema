package explanation

import (
	"errors"
	"testing"
)

// A1538 (REQ-EXP-001, INV-14): the templates of two packs are merged per locale; a key both hold is a refusal, never an override, and each entry keeps the version of the bytes it came from.
func TestMergingTheTemplatesOfTwoPacksKeepsEachKeyAndItsVersionAndRefusesACollision(t *testing.T) {
	a, err := ParseTemplates(map[string][]byte{"en-NG": []byte(`{"one.outcome/CLASS_A": "First text."}`)})
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseTemplates(map[string][]byte{"en-NG": []byte(`{"two.outcome/CLASS_A": "Second text."}`), "fr-FR": []byte(`{"two.outcome/CLASS_A": "Texte."}`)})
	if err != nil {
		t.Fatal(err)
	}
	m, err := a.Merge(b)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	ea, oka := m.byLocale["en-NG"]["one.outcome/CLASS_A"]
	eb, okb := m.byLocale["en-NG"]["two.outcome/CLASS_A"]
	if !oka || !okb || ea.version == eb.version || ea.version != a.byLocale["en-NG"]["one.outcome/CLASS_A"].version || eb.version != b.byLocale["en-NG"]["two.outcome/CLASS_A"].version {
		t.Fatalf("the merged set lost a key or its version: %+v %+v", ea, eb)
	}
	if _, ok := m.byLocale["fr-FR"]["two.outcome/CLASS_A"]; !ok {
		t.Fatal("a locale only the second pack holds is lost")
	}
	c, err := ParseTemplates(map[string][]byte{"en-NG": []byte(`{"one.outcome/CLASS_A": "Another text."}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Merge(c); !errors.Is(err, ErrTemplateCollision) {
		t.Fatalf("a key both packs hold is not refused: %v", err)
	}
	if len(a.byLocale["en-NG"]) != 1 {
		t.Fatal("the receiver was changed")
	}
}
