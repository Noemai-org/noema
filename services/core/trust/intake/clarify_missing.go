package intake

import (
	"context"
	"errors"
)

// PackQuestions is what the pack that declares an intent can ask a person (A1971, A757, A563; REQ-AMB-004; INV-14): the keys are the pack's and so are the words, and Trust reads neither text nor type. An
// answer it cannot give is an error, never a yes.
type PackQuestions interface {
	// SlotQuestion is the key of the question the pack asks for the value of one slot, when it has a text in the tenant's language; empty when the pack asks nothing for the slot or has no text.
	SlotQuestion(ctx context.Context, tenantID, intentNode, slot string) (string, error)
	// Worded says whether a question key has a text in the tenant's language.
	Worded(ctx context.Context, tenantID, key string) (bool, error)
	// KeySlots are the slots of the node that must be heard well on a spoken turn (REQ-AMB-007: an amount, a party, a time), in the pack's order.
	KeySlots(ctx context.Context, tenantID, intentNode string) ([]string, error)
}

// MissingPartError is the answer of a Candidates port that could not search because the message does not say a part the search needs. Slot is the pack's slot for that part.
type MissingPartError struct {
	Slot  string
	Cause error
}

func (e *MissingPartError) Error() string {
	return "intake: the message does not give what the candidates search needs"
}

// Unwrap keeps the port's own error reachable.
func (e *MissingPartError) Unwrap() error { return e.Cause }

var errNoQuestions = errors.New("intake: the pack's questions could not be read")
