package intake

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ClarificationFacts is what the intake needs to say what a CLARIFY asks beyond the question itself (A803, interim, relayed; A795, A786; REQ-AMB-004, REQ-AMB-006; INV-21). Every
// answer comes from the Record or from the verified pack, never from a request or a model, and every error is fail closed: the evaluation ends in UNKNOWN INTERNAL_ERROR and nothing is recorded.
// It is a field of the Service, not of Ports, and optional: a service with none records no CLARIFY, as before.
type ClarificationFacts interface {
	// Asked is the number of CLARIFICATION_REQUESTED events the Record holds for the intent (its correlation) and the slot. The round of the next question is that number plus one.
	Asked(ctx context.Context, tenantID, correlationID, slot string) (int, error)
	// SetVersion is the version of the candidate set setID for the intent: one plus the CANDIDATES_RESOLVED events of the same intent recorded before the set's own. A set the Record does
	// not hold for the intent is an error.
	SetVersion(ctx context.Context, tenantID, correlationID, setID string) (int64, error)
	// NextSetVersion is the version of a set that this decision itself records (the Writer appends the ranking in the decision's own transaction, A1290): one plus the CANDIDATES_RESOLVED
	// events the Record already holds for the intent. A set the Record already holds is an error.
	NextSetVersion(ctx context.Context, tenantID, correlationID, setID string) (int64, error)
	// Expiry is how long a question stays open, from the trust limits of the pack that declares the intent node, or the shortest any loaded pack of the tenant states when the node is not known
	// (A1972); a value that is not positive is refused.
	Expiry(ctx context.Context, tenantID, intentNode string) (time.Duration, error)
}

// RecordedChoices says from the Record whether the reference in one slot of an intent version is the one the person chose when they were asked (A1969; REQ-AMB-005; INV-02, INV-12, INV-21): the
// version, or a version it was made from by answers about other slots only, was made by that person's own answer to a question that offered candidates for the slot. An answer it cannot give is an
// error, never a yes. It is a field of the Service and optional: with none, every reference is held to the ranking (A1297).
type RecordedChoices interface {
	Chose(ctx context.Context, tenantID, principalID, correlationID, intentID string, version int, slot string) (bool, error)
}

// Errors of recording a CLARIFY. Each ends the evaluation in UNKNOWN INTERNAL_ERROR and records nothing (INV-16).
var (
	// ErrNoMissingSlot is returned when the intent names no slot to ask about: no declared order, or every slot resolved.
	ErrNoMissingSlot = errors.New("intake: there is no missing required slot to ask about")
	// ErrClarifyRounds is returned when the question would be asked more times than the ceiling allows (platform/ceilings.MaxClarificationRounds): it is refused, not clamped.
	ErrClarifyRounds = errors.New("intake: the question has been asked the most times it may be")
	// ErrBadClarifyFacts is returned when the history, the set version or the expiry cannot be used.
	ErrBadClarifyFacts = errors.New("intake: the clarification facts are not usable")
)

// ExpiryLimits is the one accessor of the pack's trust limits that a question's expiry is read from (platform/trustlimits.Limits has it, A803 item 1, merged in #1127). The package declares
// what it reads and imports no pack code.
type ExpiryLimits interface {
	ClarificationExpiryMS() (int, error)
}

// LimitsExpiry answers ClarificationFacts.Expiry from the tenant's verified pack limits: Limits returns them for the tenant, and a tenant with none, or an accessor that cannot answer, is an
// error (fail closed, INV-16). No number is held here (AGENT-16). The composition embeds it next to the two Record reads.
type LimitsExpiry struct {
	Limits func(ctx context.Context, tenantID string) (ExpiryLimits, error)
}

// Expiry is how long a question stays open: the pack's clarification expiry.
func (l LimitsExpiry) Expiry(ctx context.Context, tenantID string) (time.Duration, error) {
	if l.Limits == nil {
		return 0, ErrBadClarifyFacts
	}
	limits, err := l.Limits(ctx, tenantID)
	if err != nil || limits == nil {
		return 0, fmt.Errorf("intake: the tenant's trust limits: %w", errOrBad(err))
	}
	ms, err := limits.ClarificationExpiryMS()
	if err != nil {
		return 0, fmt.Errorf("intake: the clarification expiry: %w", err)
	}
	if ms <= 0 {
		return 0, ErrBadClarifyFacts
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// errOrBad is err, or ErrBadClarifyFacts when a lookup gave neither limits nor an error.
func errOrBad(err error) error {
	if err != nil {
		return err
	}
	return ErrBadClarifyFacts
}
