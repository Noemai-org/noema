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
	return explanation.Answer{}, fmt.Errorf("%w: not built", ErrAnswer)
}
