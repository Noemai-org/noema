package explanation

import (
	"maps"
	"testing"
)

// UND-07, RES-03 (A1650, A1957): a refusal's own parts (advice_do and the like) are texts of that refusal, not reasons of their own. A pack that words one must not name a reason the facts source
// then refuses, which stopped the whole core from starting.
func TestAPartOfARefusalIsNotAReason(t *testing.T) {
	tpl, err := ParseTemplates(map[string][]byte{"xx": []byte(`{"acme.meta.other/REJECT_NOT_OFFERED":"No.","acme.meta.other/REJECT_NOT_OFFERED/advice_do":"Ask a person.","acme.meta.other/REJECT_ONLY_A_PART/advice_do":"Ask."}`)})
	if err != nil {
		t.Fatal(err)
	}
	if got := tpl.ExplainableRejects("acme.meta.other"); !maps.Equal(got, map[string]bool{"NOT_OFFERED": true}) {
		t.Errorf("reasons %v, want the one refusal", got)
	}
}
