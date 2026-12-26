package explanation

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// advice renders the pack's text for the advice in the facts (REQ-RES-003). With no advice there is none, and no rule. The pack keys both the advice codes and the text by class, so one text
// covers the codes of its class. Anything that keeps the text from being shown is a rule code, and the whole answer is then blocked: the advice is never dropped and the rest shown. The event
// names one template version (the summary's), so a text of another file is refused: the Record could not prove it.
func (e *Explainer) advice(f contracts.ExplanationFactsV3, summary Rendered, forbidden []string) (*AdviceText, []string) {
	if len(f.Advice) == 0 {
		return nil, nil
	}
	r, err := FallbackPart(e.c.Templates, f, PartAdviceDoNot)
	switch {
	case errors.Is(err, ErrSlot):
		return nil, []string{"SLOT_UNRESOLVED"}
	case err != nil:
		return nil, []string{"NO_ADVICE_TEMPLATE"}
	case r.TemplateVersion != summary.TemplateVersion:
		return nil, []string{"ADVICE_TEMPLATE_VERSION"}
	}
	if problems := Validate(e.c.Templates, r, f, forbidden); len(problems) > 0 {
		return nil, ruleCodes(problems)
	}
	if problems := validateJoined(e.c.Templates, joined(summary.Text, r.Text), []Rendered{summary, r}, f, forbidden); len(problems) > 0 {
		return nil, ruleCodes(problems)
	}
	return &AdviceText{Text: r.Text, TemplateID: r.TemplateID, FactIDs: r.FactIDs}, nil
}

// joined is the text a person reads: the summary and then the advice.
func joined(summary, advice string) string { return summary + " " + advice }
