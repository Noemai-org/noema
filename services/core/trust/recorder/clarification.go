package recorder

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/platform/resourceref"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// clarification.go maps a CLARIFY decision to the clarification object its Decision Record carries (the member is typed as clarification.v1, which decision-record.v3 references; the object is
// checked against clarification.v2, A2224(b), so it satisfies both: version 2 only narrows version 1's strings) (A563, A786; REQ-AMB-004). The question is the decision's own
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
	if err := checkOffered(q, f); err != nil {
		return nil, err
	}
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
	var checked contracts.ClarificationV2
	if err := checked.UnmarshalJSON(raw); err != nil {
		return nil, fmt.Errorf("%w: the clarification does not satisfy clarification.v2: %w", ErrRequest, err)
	}
	// clarification.v2 (A2224(b)) holds the shared digit guard at its free-text members (the producer sets no question_text, so the option labels are the site); the generated decoder checks shape, not patterns, so the guard is applied here.
	if checked.Options != nil {
		for _, o := range *checked.Options {
			if payloadguard.SharedRun(o.Label) {
				return nil, fmt.Errorf("%w: an option's label breaks the shared digit guard of clarification.v2", ErrRequest)
			}
		}
	}
	if f.Round < 1 || f.Round > ceilings.MaxClarificationRounds {
		return nil, fmt.Errorf("%w: the round is outside the contract's bounds", ErrRequest)
	}
	return out, nil
}

// checkOffered refuses a question that does not name one resource for each option it shows (A2318; SoT 38.3): its event could not say what it disclosed. A SLOT question shows none and names none.
func checkOffered(q *decide.Clarification, f *NewClarification) error {
	if len(f.OfferedRefs) != len(q.Options) {
		return fmt.Errorf("%w: a question names one resource for each option it offers", ErrRequest)
	}
	for _, ref := range f.OfferedRefs {
		if _, _, _, err := resourceref.Parse(ref); err != nil {
			return fmt.Errorf("%w: an option's resource is not a resource reference", ErrRequest)
		}
	}
	return nil
}

// clarificationRequested is the payload of CLARIFICATION_REQUESTED: identifiers, the slot name, the mode, the round, the expiry and, in
// `offered_refs`, the resource behind each option that was shown, with its last four digits only (A2318, REQ-SEC-003), so the Record's guard needs no exemption for it. Never the labels or the template text.
func clarificationRequested(c *contracts.ClarificationV1, decisionID string, offered []string) map[string]any {
	mode := string(contracts.ClarificationV1ModeOPTIONS)
	if c.Mode != nil {
		mode = string(*c.Mode)
	}
	shown := make([]string, len(offered))
	for i, ref := range offered {
		shown[i] = payloadguard.Mask(ref)
	}
	return map[string]any{"clarification_id": string(c.ClarificationId), "decision_id": decisionID, "slot": string(c.Slot), "mode": mode, "round": c.Round, "expires_at": string(c.ExpiresAt), "offered_refs": shown}
}
