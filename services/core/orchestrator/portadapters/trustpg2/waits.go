package trustpg2

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrWaitTime is returned when a stored WAIT names no readable time: no other time is taken in its place.
var ErrWaitTime = errors.New("trustpg2: the stored wait names no readable time")

// Waits reads the time a WAIT Decision Record named, as the Trust login of one tenant (REQ-RES-005; T11).
type Waits struct {
	Pool *pgxpool.Pool
}

// Until is the time at which the conversation's latest WAIT is to be evaluated again (reevaluate_at). It is a read, for this tenant only; a conversation with no WAIT is not found. Whether the investigation
// still waits is its row's to say.
func (w Waits) Until(ctx context.Context, tenantID, correlationID string) (time.Time, bool, error) {
	if !hasDeadline(ctx) || w.Pool == nil || !safeRe.MatchString(tenantID) || !safeRe.MatchString(correlationID) {
		return time.Time{}, false, ErrRequestForm
	}
	var until *string
	err := w.Pool.QueryRow(ctx, `SELECT json ->> 'reevaluate_at' FROM decision_record WHERE tenant_id = $1 AND outcome = 'WAIT' AND json ->> 'correlation_id' = $2
		ORDER BY (json ->> 'issued_at')::timestamptz DESC, decision_id COLLATE "C" DESC LIMIT 1`, tenantID, correlationID).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("trustpg2: read the wait: %w", err)
	}
	if until == nil {
		return time.Time{}, false, ErrWaitTime
	}
	at, err := time.Parse(time.RFC3339, *until)
	if err != nil {
		return time.Time{}, false, ErrWaitTime
	}
	return at.UTC(), true, nil
}
