package intake

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// lowKeySlotSpeech is the flag of a spoken turn whose key slots were not heard well (REQ-AMB-007, A1970). Understanding raises it from the pack's threshold.
const lowKeySlotSpeech = "KEY_SLOT_LOW_ASR_CONFIDENCE"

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

// t7Missing asks for the part of the message that is missing when there are no candidates to ask about (A1971): the part the search needs, or the first required slot of the pack's order that is not
// resolved. Any other failure of the search is a failure of the step.
func (e *evaluation) t7Missing(ctx context.Context, u decide.UnresolvedIntent, cause error) decide.StepResult {
	var part *MissingPartError
	slot := ""
	switch {
	case e.svc.Questions == nil:
		return decide.FailStep(cause)
	case errors.As(cause, &part):
		slot = part.Slot
	case errors.Is(cause, ErrCandidatesNotNeeded):
		slot = e.firstMissingSlot()
	default:
		return decide.FailStep(cause)
	}
	return e.askSlot(ctx, u, slot)
}

// t7KeySlot asks about a spoken turn that was not heard well: the pack's question for a key slot, first for one the message gave a value for (that value is what is in doubt), then for any other.
func (e *evaluation) t7KeySlot(ctx context.Context, u decide.UnresolvedIntent) decide.StepResult {
	keys, err := e.svc.Questions.KeySlots(ctx, e.req.Session.TenantID, e.intent.IntentNode)
	if err != nil {
		return decide.FailStep(errors.Join(errNoQuestions, err))
	}
	for _, given := range []bool{true, false} {
		for _, slot := range keys {
			if _, has := e.intent.Slots[slot]; has != given {
				continue
			}
			key, err := e.svc.Questions.SlotQuestion(ctx, e.req.Session.TenantID, e.intent.IntentNode, slot)
			if err != nil {
				return decide.FailStep(errors.Join(errNoQuestions, err))
			}
			if key != "" {
				return e.askSlot(ctx, u, slot)
			}
		}
	}
	return e.askSlot(ctx, u, "")
}

// askSlot is the CLARIFY of SLOT mode for one slot, or the handoff when there is no slot to name or the pack has no text to ask for it with.
func (e *evaluation) askSlot(ctx context.Context, u decide.UnresolvedIntent, slot string) decide.StepResult {
	reason, err := decide.Core("MISSING_SLOT")
	if err != nil {
		return decide.FailStep(err)
	}
	key := ""
	if slot != "" {
		if key, err = e.svc.Questions.SlotQuestion(ctx, e.req.Session.TenantID, e.intent.IntentNode, slot); err != nil {
			return decide.FailStep(errors.Join(errNoQuestions, err))
		}
	}
	if key == "" {
		return stopWith(u.Escalate(reason))
	}
	e.askedSlot = slot
	return stopWith(u.Clarify(decide.Clarification{Mode: decide.ModeSlot, QuestionKey: key}, reason))
}
