package explanation_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// NEU-10, DEBT-72 slice B (A1544; REQ-EXP-002; INV-13, INV-14): a template is found under either name of a renamed classification, whichever name the facts carry, and nothing else is borrowed.
// SYNTHETIC.

var renamedNames = [][2]string{ // the old name, the neutral name (A1067)
	{string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED), string(contracts.EnumsV3TransactionClassificationORIGINAPPLIEDCOUNTERPARTUNCONFIRMED)},
	{string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING), string(contracts.EnumsV3TransactionClassificationFINALITYPENDING)},
	{string(contracts.EnumsV1TransactionClassificationREVERSALPENDING), string(contracts.EnumsV3TransactionClassificationCOMPENSATIONPENDING)},
	{"REVERSED_CONFIRMED", string(contracts.EnumsV3TransactionClassificationCOMPENSATIONCONFIRMED)},
}

// The four pairings of a pack's key and the facts' name: the summary and a part render from the pack's own key, and the validator accepts them.
func TestATemplateIsFoundUnderEitherNameOfARenamedClass(t *testing.T) {
	for _, r := range renamedNames {
		for _, key := range r {
			tpl := partTemplates(t, map[string]string{partOutcome + "/" + key: "The item is being checked.", partOutcome + "/" + key + "/found": "We found the item."})
			for _, class := range r {
				f := facts(partOutcome, class)
				summary, err := explanation.Fallback(tpl, f)
				if err != nil || summary.TemplateID != "en-NG/"+partOutcome+"/"+key {
					t.Errorf("key %s, facts %s: %q, %v", key, class, summary.TemplateID, err)
					continue
				}
				part, err := explanation.FallbackPart(tpl, f, explanation.PartFound)
				if err != nil || part.TemplateID != summary.TemplateID+"/found" {
					t.Errorf("key %s, facts %s, part: %q, %v", key, class, part.TemplateID, err)
				}
				for _, out := range []explanation.Rendered{summary, part} {
					if p := explanation.Validate(tpl, out, f, []string{"never-said"}); len(p) != 0 {
						t.Errorf("key %s, facts %s: %v", key, class, p)
					}
				}
			}
		}
	}
}

// Every renamed class the real pack holds a template for reads the same text under both names.
func TestThePacksTemplatesReadTheSameUnderBothNames(t *testing.T) {
	tpl, read := load(t), 0
	for _, key := range summaryKeys(tpl) {
		outcome, class, _ := strings.Cut(key, "/")
		for _, r := range renamedNames {
			if class != r[0] {
				continue
			}
			read++
			old, err1 := explanation.Fallback(tpl, facts(outcome, r[0]))
			now, err2 := explanation.Fallback(tpl, facts(outcome, r[1]))
			if err1 != nil || err2 != nil || old.Text != now.Text || old.TemplateID != now.TemplateID || old.TemplateVersion != now.TemplateVersion {
				t.Errorf("%s: %q (%v) and %q (%v)", key, old.TemplateID, err1, now.TemplateID, err2)
			}
		}
	}
	if read == 0 {
		t.Fatal("the pack holds no template of a renamed class: this test proves nothing")
	}
}

// A pack that holds a text under both names gives the one under the name the facts carry: the other name is only where there is none.
func TestTheNameTheFactsCarryComesFirst(t *testing.T) {
	for _, r := range renamedNames {
		tpl := partTemplates(t, map[string]string{partOutcome + "/" + r[0]: "The item is being checked.", partOutcome + "/" + r[1]: "The item is still open."})
		for _, class := range r {
			if out, err := explanation.Fallback(tpl, facts(partOutcome, class)); err != nil || out.TemplateID != "en-NG/"+partOutcome+"/"+class {
				t.Errorf("%s: %q, %v", class, out.TemplateID, err)
			}
		}
	}
}

// Nothing is borrowed: another class, another outcome, a word outside the twelve and a verdict have only their own key; a text of another class is refused by the validator.
func TestTheSecondNameBorrowsNoOtherTemplate(t *testing.T) {
	tpl := partTemplates(t, map[string]string{partOutcome + "/" + string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING): "The item is being checked.", partOutcome + "/REVERSED_CONFIRMED": "The item was returned.", "sim.outcome.blank/": "A blank class."})
	for _, class := range []string{"COMPENSATION_PENDING", "SUCCESS_CONFIRMED", "ACHIEVED", "SYN_WORD", "finality_pending", ""} {
		if r, err := explanation.Fallback(tpl, facts(partOutcome, class)); !errors.Is(err, explanation.ErrNoTemplate) {
			t.Errorf("%q rendered %q, %v", class, r.TemplateID, err)
		}
	}
	if _, err := explanation.Fallback(tpl, facts("sim.outcome.other", "FINALITY_PENDING")); !errors.Is(err, explanation.ErrNoTemplate) {
		t.Errorf("another outcome: %v", err)
	}
	if _, err := explanation.Fallback(tpl, facts("sim.outcome.blank", "SYN_WORD")); !errors.Is(err, explanation.ErrNoTemplate) {
		t.Errorf("a key with no class: %v", err)
	}
	returned, err := explanation.Fallback(tpl, facts(partOutcome, "COMPENSATION_CONFIRMED"))
	if err != nil {
		t.Fatal(err)
	}
	if p := explanation.Validate(tpl, returned, facts(partOutcome, "FINALITY_PENDING"), []string{"never-said"}); len(p) == 0 {
		t.Error("the text of another class passed the validator")
	}
}
