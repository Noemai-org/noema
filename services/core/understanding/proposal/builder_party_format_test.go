package proposal_test

// BEN-39, A2277 (SR2's carried note on noema#1589, `builder.go`): a Party slot's surface form is the agent's text and it reaches the Record and Trust's ranking. Control characters were refused;
// the invisible format characters (zero-width, bidirectional override and isolate, byte-order mark) were not, so two names that look the same could differ. They are refused too. SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

func TestA2277ACounterpartyWithAnInvisibleFormatCharacterIsRefused(t *testing.T) {
	b, err := proposal.NewBuilder([]byte(termsPack))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"zero-width space": `"Kestrel\u200bSupplies"`, "right-to-left override": `"Kestrel\u202eSupplies"`, "left-to-right isolate": `"\u2066Kestrel Supplies"`,
		"byte-order mark": `"\ufeffKestrel Supplies"`, "soft hyphen": `"Kestrel\u00adSupplies"`} {
		_, err := b.Build(proposalOf(t, termsBody("counterparty", value)), agent(), ref)
		var e *proposal.Error
		if !errors.As(err, &e) || e.Reason != proposal.ReasonParamValue {
			t.Errorf("%s: err = %v, want PARAM_VALUE", name, err)
		}
	}
}
