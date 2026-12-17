package sealedfacts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
)

// Implements REQ-CAP-006, INV-02, INV-14, AGENT-09. The declaration is data a pack ships; the loader is strict and fails closed.

const goodDecl = `{"label":"SYNTHETIC","source":"x.src.one","facts":[{"name":"pending_text","field":"pending","form":"text"},{"name":"pending_digest","field":"pending","form":"sha256_hex"}]}`

func TestALoadedDeclarationReadsTheTextAndItsDigestFromOneMember(t *testing.T) {
	d, err := Load([]byte(goodDecl))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.Source != "x.src.one" {
		t.Fatalf("source = %q", d.Source)
	}
	got, ok := d.Read(map[string]any{"pending": "a@example.test", "other": "ignored"})
	if !ok {
		t.Fatal("a payload with the member gave no facts")
	}
	sum := sha256.Sum256([]byte("a@example.test"))
	if got["pending_text"] != "a@example.test" || got["pending_digest"] != hex.EncodeToString(sum[:]) || len(got) != 2 {
		t.Fatalf("facts = %v", got)
	}
}

func TestAPayloadWithoutTheMemberOrWithANonTextOrEmptyOrHugeValueGivesNoFactAtAll(t *testing.T) {
	d, err := Load([]byte(goodDecl))
	if err != nil {
		t.Fatal(err)
	}
	huge := make([]byte, MaxTextBytes+1)
	for i := range huge {
		huge[i] = 'a'
	}
	for name, payload := range map[string]map[string]any{
		"absent": {"other": "x"}, "empty": {"pending": ""}, "number": {"pending": 12}, "null": {"pending": nil}, "huge": {"pending": string(huge)},
	} {
		if got, ok := d.Read(payload); ok || got != nil {
			t.Fatalf("%s: facts = %v, %v; want none (nothing is guessed)", name, got, ok)
		}
	}
}

func TestTheLoaderRefusesEverythingButTheClosedForm(t *testing.T) {
	for name, raw := range map[string]string{
		"unknown member":    `{"label":"SYNTHETIC","source":"s","facts":[{"name":"a","field":"f","form":"text"}],"extra":1}`,
		"unknown form":      `{"label":"SYNTHETIC","source":"s","facts":[{"name":"a","field":"f","form":"md5"}]}`,
		"no facts":          `{"label":"SYNTHETIC","source":"s","facts":[]}`,
		"no source":         `{"label":"SYNTHETIC","source":"","facts":[{"name":"a","field":"f","form":"text"}]}`,
		"duplicate name":    `{"label":"SYNTHETIC","source":"s","facts":[{"name":"a","field":"f","form":"text"},{"name":"a","field":"g","form":"text"}]}`,
		"reserved name":     `{"label":"SYNTHETIC","source":"s","facts":[{"name":"original_magnitude","field":"f","form":"text"}]}`,
		"bad name":          `{"label":"SYNTHETIC","source":"s","facts":[{"name":"A b","field":"f","form":"text"}]}`,
		"duplicate member":  `{"label":"SYNTHETIC","source":"s","source":"t","facts":[{"name":"a","field":"f","form":"text"}]}`,
		"trailing document": goodDecl + ` {}`,
		"not json":          `nope`,
	} {
		if _, err := Load([]byte(raw)); !errors.Is(err, ErrDeclaration) {
			t.Errorf("%s: err = %v, want ErrDeclaration", name, err)
		}
	}
}
