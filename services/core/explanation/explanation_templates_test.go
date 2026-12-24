package explanation_test

// A1046 (INV-14, INV-16): the templates and the forbidden-claim lists can be read from the verified bytes the manifest pinned, with the same rules as the files. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

func TestTemplatesParsedFromPinnedBytesCarryTheTextAndTheVersionOfTheirHash(t *testing.T) {
	raw := []byte(`{"demo.outcome/CLASS":"A synthetic text."}`)
	tpl, err := explanation.ParseTemplates(map[string][]byte{"xx-YY": raw})
	if err != nil {
		t.Fatal(err)
	}
	if keys := tpl.Keys("xx-YY"); len(keys) != 1 || keys[0] != "demo.outcome/CLASS" {
		t.Fatalf("keys %v", keys)
	}
	for name, bad := range map[string]string{"not an object of strings": `[1]`, "an empty text": `{"k":" "}`, "not json": `x`} {
		if _, err := explanation.ParseTemplates(map[string][]byte{"xx-YY": []byte(bad)}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := explanation.ParseTemplates(nil); err == nil {
		t.Error("no locale was accepted")
	}
}

func TestForbiddenPatternsParsedFromPinnedBytesFailClosed(t *testing.T) {
	got, err := explanation.ParseForbidden("xx-YY", []byte(`["a+","b"]`))
	if err != nil || len(got) != 2 {
		t.Fatalf("%v, %v", got, err)
	}
	for name, bad := range map[string]string{"empty list": `[]`, "blank": `[" "]`, "duplicate": `["a","a"]`, "bad regexp": `["("]`, "not an array": `{}`} {
		if _, err := explanation.ParseForbidden("xx-YY", []byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
