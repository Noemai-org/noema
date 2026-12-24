package slotanswer

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Labels reads the candidates a question offered again, as the session's own, with every label of each.
type Labels interface {
	Described(ctx context.Context, s understanding.Session, intentID string, version int, slot string, offered []string) (now []decide.Described, answerWords []string, ok bool, err error)
}

// Match is a stub: no words name an option yet.
func (h OptionHandler) Match(context.Context, understanding.Session, string, string) (optionID string, ok bool, err error) {
	return "", false, nil
}
