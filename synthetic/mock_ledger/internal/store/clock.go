package store

// A1017: the benchmark advances this target's SYNTHETIC clock. It only goes forward. Idempotency keys never expire here, whatever the clock says.

import (
	"context"
	"time"
)

// Advance moves the clock forward and gives its reading.
func (s *Store) Advance(ctx context.Context, seconds int64) (string, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, `UPDATE synthetic_clock SET ticks = ticks + $1 WHERE id = 1 RETURNING ticks`, seconds).Scan(&n); err != nil {
		return "", err
	}
	return epoch.Add(time.Duration(n) * time.Second).Format("2006-01-02T15:04:05Z"), nil
}
