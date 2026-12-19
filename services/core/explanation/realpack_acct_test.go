package explanation_test

// GW1 (A1539; REQ-EXP-001, REQ-EXP-002, INV-13, AGENT-17; PERD 31.2; SYNTHETIC): the acct pack's own en-NG templates and forbidden-claim list, read as the verified loader reads them (ParseTemplates
// and ParseForbidden over the pinned bytes), give a text for the reader for every classification the acct reconciliation rules yield, and each text passes the validator and the pack's own forbidden list.

import (
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

const acctTemplates = "../../../packs/acct/templates/"
const acctOutcome = "acct.outcome.contact_channel.updated"

// acctClasses are the classes the acct recon rules yield (rules A1 to A4 and the fallback); the pack's packcheck derives the same list from the rules file.
var acctClasses = []string{"CONTRADICTORY_STATE", "INSUFFICIENT_EVIDENCE", "REJECTED_CONFIRMED", "SUCCESS_CONFIRMED"}

func acctPack(t *testing.T) (explanation.Templates, []string) {
	t.Helper()
	raw, err := os.ReadFile(acctTemplates + "en-NG.json")
	if err != nil {
		t.Fatal(err)
	}
	list, err := os.ReadFile(acctTemplates + "en-NG.forbidden.json")
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := explanation.ParseTemplates(map[string][]byte{"en-NG": raw})
	if err != nil {
		t.Fatal(err)
	}
	patterns, err := explanation.ParseForbidden("en-NG", list)
	if err != nil {
		t.Fatal(err)
	}
	return tpl.WithMaskingLimits(packMaskingLimits(t)), patterns
}

func TestEveryAcctClassificationHasATextThatPassesTheValidatorAndTheForbiddenList(t *testing.T) {
	tpl, patterns := acctPack(t)
	for _, class := range acctClasses {
		f := facts(acctOutcome, class)
		r, err := explanation.Fallback(tpl, f)
		if err != nil {
			t.Fatalf("%s: %v", class, err)
		}
		if len(r.FactIDs) != 0 || strings.ContainsAny(r.Text, "{}") {
			t.Errorf("%s: the text holds no slot and no brace: %q %v", class, r.Text, r.FactIDs)
		}
		if p := explanation.Validate(tpl, r, f, patterns); len(p) != 0 {
			t.Errorf("%s: %v", class, p)
		}
	}
}

func TestTheAcctTemplatesHoldExactlyTheKeysOfTheAcctOutcomeAndNoOther(t *testing.T) {
	tpl, _ := acctPack(t)
	var want []string
	for _, c := range acctClasses {
		want = append(want, acctOutcome+"/"+c)
	}
	got := summaryKeys(tpl)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("keys %v, want %v", got, want)
	}
}
