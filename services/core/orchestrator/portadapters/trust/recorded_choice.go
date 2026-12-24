package trustport

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

var _ intake.RecordedChoices = (*ClarifyHistory)(nil)

// Chose implements intake.RecordedChoices over the tenant's Record (A1969; REQ-AMB-005; INV-12, INV-21). The version's own answer is the row directly before its admission (intentstore.AnsweredBy).
// A text answer about another slot leaves the reference as it was, so the version before it is asked in turn; a version no answer made, or one another person made, is no choice.
func (h *ClarifyHistory) Chose(ctx context.Context, tenantID, principalID, correlationID, intentID string, version int, slot string) (bool, error) {
	rows, err := h.rows(ctx, tenantID)
	if err != nil {
		return false, err
	}
	for ; version > 1 && principalID != ""; version-- {
		id := intentstore.AnsweredBy(rows, correlationID, intentID, version)
		if id == "" {
			return false, nil
		}
		asked, mode, person := questionOf(rows, correlationID, id)
		if person != principalID {
			return false, nil
		}
		switch mode {
		case contracts.ClarificationV1ModeOPTIONS, contracts.ClarificationV1ModeATTRIBUTE:
			return asked == slot, nil
		case contracts.ClarificationV1ModeSLOT:
			if asked == slot {
				return false, nil
			}
		default:
			return false, nil
		}
	}
	return false, nil
}

// questionOf is the slot and the mode the Record holds for one question of a conversation, and the end user who answered it; empty for whatever the rows do not say.
func questionOf(rows []chain.Row, correlationID, clarificationID string) (slot string, mode contracts.ClarificationV1Mode, person string) {
	for _, r := range rows {
		if r.CorrelationID != correlationID || r.ObjectRef != clarificationID {
			continue
		}
		switch r.EventType {
		case eventClarificationRequested:
			var p struct {
				Slot string                        `json:"slot"`
				Mode contracts.ClarificationV1Mode `json:"mode"`
			}
			if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
				return "", "", ""
			}
			slot, mode = p.Slot, p.Mode
		case eventClarificationAnswered:
			kind, id, _ := strings.Cut(r.Actor, ":")
			if chain.KindOfStored(kind) == chain.KindEndUser {
				person = id
			}
		}
	}
	return slot, mode, person
}
