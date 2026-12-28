package reconstruct

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The rules of payload_text.go stand for two contract patterns RE2 cannot read and for the Record guard's rule on three paths (REQ-SEC-003, A154, A331). SYNTHETIC data only.

// answerPattern is the pattern of a text member of the answer contract (investigation-response.v1 last_answer).
func answerPattern(t testing.TB, member string) string {
	t.Helper()
	type schema struct {
		Properties map[string]struct {
			Ref     string `json:"$ref"`
			Pattern string `json:"pattern"`
			Items   struct {
				Pattern string `json:"pattern"`
			} `json:"items"`
		} `json:"properties"`
	}
	read := func(name string) (doc schema) {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", name))
		if err == nil {
			err = json.Unmarshal(raw, &doc)
		}
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	doc := read(filepath.Base(read("investigation-response.v1.json").Properties["last_answer"].Ref))
	return doc.Properties[member].Pattern + doc.Properties[member].Items.Pattern
}

// textRuleOf is the rule a string member of the contract is checked by: only a pattern that is exactly one of these four has one.
func textRuleOf(t testing.TB, node map[string]any) textRule {
	t.Helper()
	if node["type"] != "string" || node["enum"] != nil {
		return textNone
	}
	switch p, _ := node["pattern"].(string); p {
	case `^trust\.ed25519\.[1-9][0-9]{0,5}$`:
		return textKeyID
	case `^[0-9a-f]{128}$`:
		return textSignature
	case answerPattern(t, "found"):
		return textDigits
	case answerPattern(t, "case_ref_masked"):
		return textMasked
	}
	return textNone
}

// shownText returns the second alternative of a node whose first is a whole money string.
func shownText(node map[string]any) (map[string]any, bool) {
	alts, _ := node["anyOf"].([]any)
	if len(alts) != 2 || alts[0].(map[string]any)["pattern"] != `^[A-Z]{3} [0-9]{1,3}(,[0-9]{3}){0,2}(\.[0-9]{2})?$` {
		return nil, false
	}
	return alts[1].(map[string]any), true
}

// Every shared vector (contracts/fixtures/digit_run_vectors.json) gets its verdict from the rule for a claim, and the answer's own verdict from textDigits: no money exemption, and ten digits joined by commas are refused too (A317).
func TestTheDigitRuleGivesTheVerdictOfEverySharedVector(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "digit_run_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Vectors []struct {
			Name, Input, Exemption string
			Refused                bool
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Vectors) < 100 {
		t.Fatalf("%d vectors", len(f.Vectors))
	}
	for _, v := range f.Vectors {
		if got := (shape{kind: "string", text: textClaim}).stringFits(v.Input); got == v.Refused {
			t.Errorf("%s: a claim fits %v, the vector is refused %v", v.Name, got, v.Refused)
		}
		refused := v.Refused || v.Exemption != "" || v.Name == "many_groups_are_accepted" || v.Name == "money_shape_ten_integer_digits_grouped_without_decimals_hold_no_run"
		if got := (shape{kind: "string", text: textDigits}).stringFits(v.Input); got == refused {
			t.Errorf("%s: an answer fits %v, want %v", v.Name, got, !refused)
		}
	}
}

func TestEachTextRuleAdmitsOnlyItsOwnForm(t *testing.T) {
	for _, c := range []struct {
		rule textRule
		in   string
		fits bool
	}{
		{textClaim, "UAA 12,345.00", true}, {textDigits, "UAA 12,345.00", false}, {textClaim, "item 12345", false}, {textDigits, "item 1234", true},
		{textDigits, "2026-12-10T09:00:01Z", false}, // a typed value is no text: the pattern has no exemption for it
		{textMasked, "REF-\u20260001", true}, {textMasked, "***1234", true}, {textMasked, "REF-0001", false}, {textMasked, "\u202612 a 345", false}, {textMasked, "\u2026", true},
	} {
		if got := (shape{kind: "string", text: c.rule}).stringFits(c.in); got != c.fits {
			t.Errorf("rule %d, %q: fits %v, want %v", c.rule, c.in, got, c.fits)
		}
	}
	for _, rule := range []textRule{textKeyID, textSignature} { // a rule that needs a pattern admits nothing without one
		if (shape{kind: "string", text: rule}).stringFits("trust.ed25519.1") {
			t.Errorf("rule %d admits a value with no pattern", rule)
		}
	}
}
