package store

// A1333 (mirrors mock_ledger, A1017): the benchmark advances this target's SYNTHETIC clock. It only goes forward. Idempotency keys never expire here, whatever the clock says.
// A1031: a dispatch that the advanced clock has carried past the in-flight horizon never lands.

import (
	"context"
	"time"
)

// InFlightHorizonSeconds is the in-flight horizon this target declares: on its own clock, no dispatch lands later than this after it arrived.
// It is the target's value, not Noema's (AGENT-16). The clock's own ticks, one for each effect, do not count: only the time the bench advances.
const InFlightHorizonSeconds = 1

// Advance moves the clock forward and gives its reading. It waits for every apply that has passed its horizon check to commit or give up: that apply landed inside the horizon.
func (s *Store) Advance(ctx context.Context, seconds int64) (string, error) {
	s.clockMu.Lock()
	defer s.clockMu.Unlock()
	var n int64
	if err := s.pool.QueryRow(ctx, `UPDATE synthetic_clock SET ticks = ticks + $1 WHERE id = 1 RETURNING ticks`, seconds).Scan(&n); err != nil {
		return "", err
	}
	s.advanced.Add(seconds)
	return epoch.Add(time.Duration(n) * time.Second).Format("2006-01-02T15:04:05Z"), nil
}
