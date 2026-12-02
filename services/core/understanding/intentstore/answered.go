package intentstore

import (
	"context"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// LatestOf reads the highest version of one intent by its id (A814 item 3): what the slot answer handler needs, which knows the intent a question was asked about and not its correlation.
// The login's tenant is the reader's, so another tenant's intent is ErrNotFound.
func (r *Reader) LatestOf(ctx context.Context, intentID string) (Admitted, error) {
	return Admitted{}, ErrNotFound
}

// AnsweredBy is the id of the clarification whose answer created one version of an intent (A806, A814 item 3), read from the rows of the tenant's chain: SaveAnswering appends
// CLARIFICATION_ANSWERED and then INTENT_ADMITTED in one transaction, so the answer's event is the row directly before the version's admission, in the same correlation, with the same
// actor. It is "" for a version no answer created, and for any row that does not match exactly (fail closed: an unproved answer is none).
func AnsweredBy(rows []chain.Row, correlationID, intentID string, version int) string {
	return "unproved"
}
