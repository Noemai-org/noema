package answer

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/explanation"
)

// Builder makes the answer of one explanation from its rendered parts (A1957). It holds nothing and adds no word.
type Builder struct{}

var _ explanation.AnswerBuilder = Builder{}

// Build turns the parts into the answer. What is not known is said with its reason or not at all: one without the other is refused, because a half-said doubt must not be dropped silently.
func (Builder) Build(p explanation.AnswerParts) (explanation.Answer, error) {
	var in Input
	for _, m := range []struct {
		from *explanation.Rendered
		to   func(Text)
	}{
		{&p.Summary, func(t Text) { in.Summary = t }}, {&p.Next, func(t Text) { in.Next = t }}, {p.When, func(t Text) { in.When = &t }},
		{p.Found, func(t Text) { in.Found = append(in.Found, t) }}, {p.Do, func(t Text) { in.Do = append(in.Do, t) }}, {p.DoNot, func(t Text) { in.DoNot = append(in.DoNot, t) }},
	} {
		if m.from == nil {
			continue
		}
		t, err := FromRendered(*m.from)
		if err != nil {
			return explanation.Answer{}, err
		}
		m.to(t)
	}
	switch {
	case p.NotKnownWhat != nil && p.NotKnownWhy != nil:
		what, err := FromRendered(*p.NotKnownWhat)
		if err != nil {
			return explanation.Answer{}, err
		}
		why, err := FromRendered(*p.NotKnownWhy)
		if err != nil {
			return explanation.Answer{}, err
		}
		in.NotKnown = []NotKnown{{What: what, Why: why}}
	case p.NotKnownWhat != nil || p.NotKnownWhy != nil:
		return explanation.Answer{}, fmt.Errorf("%w: what is not known and why come together", ErrAnswer)
	}
	for _, v := range p.Verdicts {
		in.Verdicts = append(in.Verdicts, Verdict{Result: v})
	}
	return Build(in)
}
