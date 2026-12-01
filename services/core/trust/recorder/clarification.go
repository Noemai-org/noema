package recorder

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// clarification.go maps a CLARIFY decision to the clarification.v1 object its Decision Record carries (A563, A786; REQ-AMB-004). The question is the decision's own
// (decide.Clarification: the mode, the template key, the options the core built, "none of these"); the slot, the candidate set, the expiry and the round are the caller's
// (NewClarification); the clr_ ID is the writer's. The generated type checks the shape; the conditional rules of the contract (what each mode requires and forbids) are checked here,
// because the generated decoder does not know them (tools/contracts/validate.py checks them on the fixtures).

var (
	slotNameRe     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	candidateSetRe = regexp.MustCompile(`^cns_[0-9A-Za-z]{2,32}$`)
)

// clarificationOf builds the contract's object for a CLARIFY request. Every refusal is ErrRequest, before anything is written.
func (w *Writer) clarificationOf(r Request, id string) (*contracts.ClarificationV1, error) {
	q, f := r.Decision.Clarification(), r.Clarification
	if q == nil || f == nil {
		return nil, fmt.Errorf("%w: a CLARIFY and its clarification facts go together", ErrRequest)
	}
	if !slotNameRe.MatchString(f.Slot) || f.ExpiresAt <= w.Clock.Now().Unix() {
		return nil, fmt.Errorf("%w: the clarification names a slot out of shape or expires in the past", ErrRequest)
	}
	out := &contracts.ClarificationV1{ClarificationId: contracts.CommonV1ClarificationId(id), Slot: contracts.CommonV1SlotName(f.Slot), QuestionKey: q.QuestionKey,
		ExpiresAt: stamp(time.Unix(f.ExpiresAt, 0)), Round: int64(f.Round)}
	mode := contracts.ClarificationV1Mode(q.Mode)
	out.Mode = &mode
	switch q.Mode {
	case decide.ModeSlot:
		// Nothing to choose from: no candidate set, no options to offer, no "none of these" (A582, A593).
		if f.CandidateSetID != "" || f.CandidateSetVersion != 0 || len(q.Options) != 0 || q.Attribute != "" || q.AllowNone || q.NoneOptionID != "" {
			return nil, fmt.Errorf("%w: a SLOT question offers nothing and names no candidate set", ErrRequest)
		}
		empty := []contracts.ClarificationV1OptionsItem{}
		out.Options = &empty
	case decide.ModeOptions, decide.ModeAttribute:
		if !candidateSetRe.MatchString(f.CandidateSetID) || f.CandidateSetVersion < 1 || len(q.Options) == 0 || !q.AllowNone || q.NoneOptionID == "" {
			return nil, fmt.Errorf("%w: an OPTIONS or ATTRIBUTE question names its candidate set, its options and its none option", ErrRequest)
		}
		if q.Mode == decide.ModeAttribute {
			if q.Attribute == "" || !slotNameRe.MatchString(q.Attribute) || len(q.Options) <= 1 {
				return nil, fmt.Errorf("%w: an ATTRIBUTE question names its attribute and offers at least two options", ErrRequest)
			}
			a := contracts.CommonV1SlotName(q.Attribute)
			out.Attribute = &a
		} else if q.Attribute != "" {
			return nil, fmt.Errorf("%w: only an ATTRIBUTE question names an attribute", ErrRequest)
		}
		items := make([]contracts.ClarificationV1OptionsItem, 0, len(q.Options))
		for _, o := range q.Options {
			items = append(items, contracts.ClarificationV1OptionsItem{OptionId: o.ID, Label: o.Label})
		}
		set, version, allow, none := contracts.CommonV1CandidateSetId(f.CandidateSetID), contracts.CommonV1PositiveInt(f.CandidateSetVersion), true, q.NoneOptionID
		out.CandidateSetId, out.CandidateSetVersion, out.Options, out.AllowNone, out.NoneOptionId = &set, &version, &items, &allow, &none
	default:
		return nil, fmt.Errorf("%w: the clarification mode is not known", ErrRequest)
	}
	// The contract's own check: patterns, the round's bounds, the closed shape. Anything it refuses is the caller's request.
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("%wmarshal the clarification: %w", ErrRequest, err)
	}
	var checked contracts.ClarificationV1
	if err := checked.UnmarshalJSON(raw); err != nil {
		return nil, fmt.Errorf("%w: the clarification does not satisfy clarification.v1: %w", ErrRequest, err)
	}
	if f.Round < 1 || f.Round > ceilings.MaxClarificationRounds {
		return nil, fmt.Errorf("%w: the round is outside the contract's bounds", ErrRequest)
	}
	return out, nil
}

// clarificationRequested is the payload of CLARIFICATION_REQUESTED: identifiers, the slot name, the mode, the round and the expiry. Never the labels or the template text.
func clarificationRequested(c *contracts.ClarificationV1, decisionID string) map[string]any {
	mode := string(contracts.ClarificationV1ModeOPTIONS)
	if c.Mode != nil {
		mode = string(*c.Mode)
	}
	return map[string]any{"clarification_id": string(c.ClarificationId), "decision_id": decisionID, "slot": string(c.Slot), "mode": mode, "round": c.Round, "expires_at": string(c.ExpiresAt)}
}
