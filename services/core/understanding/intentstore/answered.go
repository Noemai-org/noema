package intentstore

import (
	"context"
	"encoding/json"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// LatestOf reads the highest version of one intent by its id (A814 item 3): what the slot answer handler needs, which knows the intent a question was asked about and not its correlation.
// The login's tenant is the reader's, so another tenant's intent is ErrNotFound.
func (r *Reader) LatestOf(ctx context.Context, intentID string) (Admitted, error) {
	return r.one(ctx, ` WHERE intent_id = $1 ORDER BY version DESC LIMIT 1`, intentID)
}

// AnsweredBy is the id of the clarification whose answer created one version of an intent (A806, A814 item 3), read from the rows of the tenant's chain: SaveAnswering appends
// CLARIFICATION_ANSWERED and then INTENT_ADMITTED in one transaction, so the answer's event is the row directly before the version's admission, in the same correlation, with the same
// actor. It is "" for a version no answer created, and for any row that does not match exactly (fail closed: an unproved answer is none).
func AnsweredBy(rows []chain.Row, correlationID, intentID string, version int) string {
	admitted := -1
	for i, r := range rows {
		if r.EventType != eventAdmitted || r.CorrelationID != correlationID || r.ObjectRef != intentID || admissionVersion(r) != version {
			continue
		}
		if admitted >= 0 {
			return "" // the version is admitted twice: the chain is inconsistent, so nothing is proved
		}
		admitted = i
	}
	if admitted < 1 {
		return ""
	}
	adm, before := rows[admitted], rows[admitted-1]
	if before.EventType != eventAnswered || before.CorrelationID != correlationID || before.Actor != adm.Actor || before.Seq != adm.Seq-1 || !clarificationRe.MatchString(before.ObjectRef) {
		return ""
	}
	return before.ObjectRef
}

// admissionVersion reads the version an INTENT_ADMITTED row carries; zero when it carries none.
func admissionVersion(r chain.Row) int {
	if r.Payload == nil {
		return 0
	}
	var p struct {
		Version int `json:"version"`
	}
	if json.Unmarshal([]byte(*r.Payload), &p) != nil {
		return 0
	}
	return p.Version
}
