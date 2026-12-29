package explanation

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The structured answer (A1957): the same render, in the parts the overlay shows. It is recorded with the explanation, so a reload is served from the Record and nothing is rendered
// again. Its words are the pack's templates only.

// VerdictFacts is the optional face of a FactsSource that gives, from one read, the facts and the Outcome verdicts of the decision's own writes. Only a verdict makes an answer "verified" (INV-04); a
// source without it never does.
type VerdictFacts interface {
	FactsAndVerdicts(ctx context.Context, s Subject, decisionID string) (contracts.ExplanationFactsV4, []contracts.EnumsV1Verdict, error)
}

// AnswerParts are the rendered and validated parts of one answer. Next is always there; a part the pack does not word is nil.
type AnswerParts struct {
	Summary, Next                                     Rendered
	Found, NotKnownWhat, NotKnownWhy, Do, DoNot, When *Rendered
	Verdicts                                          []contracts.EnumsV1Verdict
}

// AnswerBuilder makes the contract's answer from the parts, or refuses. The package answer implements it.
type AnswerBuilder interface {
	Build(p AnswerParts) (Answer, error)
}

// Codes of an explanation that was recorded without a structured answer. They go to the log, never to a person.
const (
	NoAnswerNextStep = "NO_NEXT_STEP_TEMPLATE" // the pack words no next step for the class
	NoAnswerPart     = "ANSWER_PART_UNUSABLE"  // a part the pack words cannot be filled, does not pass the checks, or is of another template file
	NoAnswerContract = "ANSWER_REFUSED"        // the parts do not make an answer the contract allows, e.g. an outcome not achieved with nothing said about it
)

func (e *Explainer) facts(ctx context.Context, s Subject, decisionID string) (contracts.ExplanationFactsV4, []contracts.EnumsV1Verdict, error) {
	if src, ok := e.c.Facts.(VerdictFacts); ok {
		return src.FactsAndVerdicts(ctx, s, decisionID)
	}
	f, err := e.c.Facts.Facts(ctx, s, decisionID)
	return f, nil, err
}

// structured gives the answer in parts, or the code that says why there is none. Nothing is made up for a part that is missing, and a part that cannot be used is never dropped from an answer: the
// explanation is then recorded with its claims and no structured answer. statesFact says that a part of the answer is filled from a fact.
func (e *Explainer) structured(f contracts.ExplanationFactsV4, summary Rendered, verdicts []contracts.EnumsV1Verdict, forbidden []string) (out *Answer, statesFact bool, noAnswer string) {
	if e.c.Answers == nil {
		return nil, false, ""
	}
	p := AnswerParts{Summary: summary, Verdicts: verdicts}
	var next *Rendered
	for part, to := range map[Part]**Rendered{PartFound: &p.Found, PartNotKnownWhat: &p.NotKnownWhat, PartNotKnownWhy: &p.NotKnownWhy, PartAdviceDo: &p.Do, PartAdviceDoNot: &p.DoNot, PartNextWhat: &next,
		PartNextWhen: &p.When} {
		if (part == PartAdviceDo || part == PartAdviceDoNot) && len(f.Advice) == 0 {
			continue // a template alone never gives advice (REQ-RES-003)
		}
		r, err := FallbackPart(e.c.Templates, f, part)
		if errors.Is(err, ErrNoTemplate) {
			continue
		}
		if err != nil || r.TemplateVersion != summary.TemplateVersion || len(Validate(e.c.Templates, r, f, forbidden)) > 0 {
			return nil, false, NoAnswerPart
		}
		*to = &r
		statesFact = statesFact || len(r.FactIDs) > 0
	}
	if next == nil {
		return nil, false, NoAnswerNextStep
	}
	p.Next = *next
	a, err := e.c.Answers.Build(p)
	if err != nil {
		return nil, false, NoAnswerContract
	}
	return &a, statesFact, ""
}
