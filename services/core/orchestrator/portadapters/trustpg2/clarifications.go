package trustpg2

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrClarificationAmbiguous is returned when more than one CLARIFY Decision Record of the tenant carries the clarification id: the lookup never picks one of two (red stub: not built).
var ErrClarificationAmbiguous = errors.New("trustpg2: more than one clarification carries the id")

// Asked is the open question a CLARIFY Decision Record asked: what the answer route needs to judge an answer (A779).
type Asked struct {
	ClarificationID string
	DecisionID      string
	CorrelationID   string
	IntentID        string
	IntentHash      string
	Slot            string
	Mode            string
	QuestionKey     string
	Round           int64
	ExpiresAt       time.Time
}

// Clarifications reads the questions the Decision Record holds, as the Trust login of one tenant.
type Clarifications struct {
	Pool *pgxpool.Pool
}

// ByID is the question the clarification id names, for this tenant only. Red stub: not built.
func (c Clarifications) ByID(ctx context.Context, tenantID, clarificationID string) (Asked, bool, error) {
	return Asked{}, false, nil
}
