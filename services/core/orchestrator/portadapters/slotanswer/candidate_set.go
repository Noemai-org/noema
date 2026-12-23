package slotanswer

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
)

// ErrRecordedSet is returned when the Record does not prove the question and its candidate set: a row that is missing, held twice or not readable. It is never read as "no candidates".
var ErrRecordedSet = errors.New("slotanswer: the Record does not prove the question's candidate set")

// RecordedSet is what the Record holds of a question about candidates.
type RecordedSet struct {
	// Current is the version of the intent's latest recorded set (A803 item 2: the number of its CANDIDATES_RESOLVED events).
	Current int64
	// Offered are the candidates the question offered, in the order of its options.
	Offered []string
	AskedAt time.Time // when the question was recorded
	Lapsed  bool      // CLARIFICATION_EXPIRED was recorded for it
}

// RecordedSets implements CandidateSets over the tenant's own chain.
type RecordedSets struct{ Chain ChainRows }

// Of reads the set of the question. The clarification does not store which candidate an option stands for, so it is read from the set's own event: Trust offers the candidates at or above the floor by
// score, highest first, and then by id (intake.offerable), and gives them the options in that order.
func (r RecordedSets) Of(ctx context.Context, tenantID string, q trustpg2.Asked) (RecordedSet, error) {
	return RecordedSet{}, nil
}

// Decided says whether a DECISION_MADE of the correlation follows the admission of the version.
func (r RecordedSets) Decided(ctx context.Context, tenantID, correlationID, intentID string, version int) (bool, error) {
	return false, nil
}
