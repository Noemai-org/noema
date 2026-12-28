package trustport

// A803 (interim, relayed; A795; REQ-AMB-004, REQ-AMB-006; INV-12, INV-16, INV-21): what the intake needs of the Record to say what a CLARIFY asks beyond its question. The round is the
// number of CLARIFICATION_REQUESTED events the Record holds for the intent and the slot, and a candidate set's version is one plus the CANDIDATES_RESOLVED events of the same intent recorded
// before the set's own. Both are read through the Record's one read path (record_read_chain_t) as the tenant's own login, which holds the tenant (REQ-SEC-004). The expiry is the pack's, from
// a source the composition gives. Every failure is an error, never a zero: a history that cannot be read must not make a first round.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	eventClarificationRequested = "CLARIFICATION_REQUESTED"
	eventClarificationAnswered  = "CLARIFICATION_ANSWERED"
	eventCandidatesResolved     = "CANDIDATES_RESOLVED"
)

// Errors of the history. The texts are fixed and name no identifier.
var (
	// ErrClarifyHistoryConfig is returned when the history has no Record reader or no expiry source.
	ErrClarifyHistoryConfig = errors.New("trustport: the clarification history needs a Record reader and an expiry source")
	// ErrClarifyHistory is returned when the Record cannot answer: it cannot be read, a row is not a document, or the set is not the intent's.
	ErrClarifyHistory = errors.New("trustport: the clarification history cannot be answered")
)

// ClarifyHistoryConfig builds a ClarifyHistory. Reads gives the tenant's Record read login (nil: no reader, an error). Expiry is the question lifetime of the tenant's pack that
// declares the intent node (A1972).
type ClarifyHistoryConfig struct {
	Reads  func(tenantID string) chain.Queryer
	Expiry func(ctx context.Context, tenantID, intentNode string) (time.Duration, error)
}

// ClarifyHistory implements intake.ClarificationFacts over the Record and the pack.
type ClarifyHistory struct{ c ClarifyHistoryConfig }

var _ intake.ClarificationFacts = (*ClarifyHistory)(nil)

// NewClarifyHistory returns a ClarifyHistory.
func NewClarifyHistory(c ClarifyHistoryConfig) *ClarifyHistory { return &ClarifyHistory{c: c} }

func (h *ClarifyHistory) rows(ctx context.Context, tenantID string) ([]chain.Row, error) {
	if h == nil || h.c.Reads == nil {
		return nil, ErrClarifyHistoryConfig
	}
	q := h.c.Reads(tenantID)
	if q == nil {
		return nil, fmt.Errorf("%w: no Record reader for the tenant", ErrClarifyHistory)
	}
	rows, err := chain.ReadChain(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrClarifyHistory, err)
	}
	return rows, nil
}

// Asked is the number of CLARIFICATION_REQUESTED events of the intent's correlation whose payload names the slot.
func (h *ClarifyHistory) Asked(ctx context.Context, tenantID, correlationID, slot string) (int, error) {
	rows, err := h.rows(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	return questionsAsked(rows, correlationID, slot)
}

// SetVersion is one plus the CANDIDATES_RESOLVED events of the intent's correlation that precede the one whose object is the set.
func (h *ClarifyHistory) SetVersion(ctx context.Context, tenantID, correlationID, setID string) (int64, error) {
	rows, err := h.rows(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	return setVersion(rows, correlationID, setID)
}

// NextSetVersion is the version of a set that is about to be recorded for the intent: one plus the CANDIDATES_RESOLVED events its correlation already has (AMB-02, A803 item 2, A1290). A set the
// Record already holds is an error: it has its version (SetVersion), and recording it again would give it a second one.
func (h *ClarifyHistory) NextSetVersion(ctx context.Context, tenantID, correlationID, setID string) (int64, error) {
	rows, err := h.rows(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	return nextSetVersion(rows, correlationID, setID)
}

// Expiry is the question lifetime for the intent node in the tenant; a value that is not positive is refused.
func (h *ClarifyHistory) Expiry(ctx context.Context, tenantID, intentNode string) (time.Duration, error) {
	if h == nil || h.c.Expiry == nil {
		return 0, ErrClarifyHistoryConfig
	}
	d, err := h.c.Expiry(ctx, tenantID, intentNode)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrClarifyHistory, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%w: the question's lifetime is not positive", ErrClarifyHistory)
	}
	return d, nil
}

// questionsAsked counts the questions of the slot in the intent's correlation. A CLARIFICATION_REQUESTED row with no payload or one that is not an object with a slot is an error: a row that
// cannot be read must not be counted as "not about this slot" (it could lower the round).
func questionsAsked(rows []chain.Row, correlationID, slot string) (int, error) {
	n := 0
	for _, r := range rows {
		if r.EventType != eventClarificationRequested || r.CorrelationID != correlationID {
			continue
		}
		if r.Payload == nil {
			return 0, fmt.Errorf("%w: a question has no payload", ErrClarifyHistory)
		}
		var p struct {
			Slot string `json:"slot"`
		}
		if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil || p.Slot == "" {
			return 0, fmt.Errorf("%w: a question's payload names no slot", ErrClarifyHistory)
		}
		if p.Slot == slot {
			n++
		}
	}
	return n, nil
}

// setVersion is one plus the sets of the intent that come before the set in chain order. A set the intent does not hold, or held twice, is an error.
func setVersion(rows []chain.Row, correlationID, setID string) (int64, error) {
	var earlier int64
	found := false
	for _, r := range rows {
		if r.EventType != eventCandidatesResolved || r.CorrelationID != correlationID {
			continue
		}
		if r.ObjectRef == setID {
			if found {
				return 0, fmt.Errorf("%w: the set is recorded twice", ErrClarifyHistory)
			}
			found = true
			continue
		}
		if !found {
			earlier++
		}
	}
	if !found {
		return 0, fmt.Errorf("%w: the intent has no such set", ErrClarifyHistory)
	}
	return earlier + 1, nil
}

// nextSetVersion counts the sets of the intent; the set itself must not be one of them, and must have a name.
func nextSetVersion(rows []chain.Row, correlationID, setID string) (int64, error) {
	if setID == "" {
		return 0, fmt.Errorf("%w: the set has no id", ErrClarifyHistory)
	}
	version := int64(1)
	for _, r := range rows {
		if r.EventType != eventCandidatesResolved || r.CorrelationID != correlationID {
			continue
		}
		if r.ObjectRef == setID {
			return 0, fmt.Errorf("%w: the set is already recorded", ErrClarifyHistory)
		}
		version++
	}
	return version, nil
}
