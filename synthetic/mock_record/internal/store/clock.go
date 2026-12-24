package store

// A1017: the benchmark advances this target's SYNTHETIC clock. It only goes forward. Idempotency keys never expire here, whatever the clock says.
// A1031: a dispatch that the advanced clock has carried past the in-flight horizon is dropped and never lands.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// InFlightHorizonSeconds is the in-flight horizon this target declares in describe: on its own clock, no dispatch lands later than this after it arrived.
// It is the target's value, not Noema's (AGENT-16). The clock's own ticks do not count: only the time the bench advances. The same number bounds a request in real time (server.ReadTimeout and RequestDeadline).
const InFlightHorizonSeconds = 10

// dispatch is one apply in flight.
type dispatch struct {
	arrived int64           // Store.advanced when it arrived
	wait    context.Context // ends when the dispatch is dropped; only a hold waits on it, so no database call is cut off
	drop    context.CancelFunc
	done    chan struct{} // closed once its transaction is over
}

func (s *Store) enter(ctx context.Context) *dispatch {
	wait, drop := context.WithCancel(ctx)
	d := &dispatch{wait: wait, drop: drop, done: make(chan struct{})}
	s.gate.RLock()
	defer s.gate.RUnlock()
	d.arrived = s.advanced
	s.flights.Store(d, nil)
	return d
}

func (s *Store) leave(d *dispatch) {
	s.flights.Delete(d)
	d.drop()
	close(d.done)
}

// past reports whether the clock has carried the dispatch beyond the horizon; the caller holds the gate.
func (s *Store) past(d *dispatch) bool { return s.advanced-d.arrived > InFlightHorizonSeconds }

// commit commits the dispatch's transaction unless the dispatch is past the horizon. The gate is held from the check through the commit, so the clock cannot pass in between (A1043).
func (s *Store) commit(ctx context.Context, tx pgx.Tx, d *dispatch) (expired bool, err error) {
	s.gate.RLock()
	defer s.gate.RUnlock()
	if s.past(d) {
		return true, nil // the caller's deferred rollback leaves nothing
	}
	return false, tx.Commit(ctx)
}

// Advance moves the clock forward and gives its reading. It returns only after every dispatch it carried past the horizon has rolled back, so the status read then calls each of them absent.
func (s *Store) Advance(ctx context.Context, seconds int64) (string, error) {
	var n int64
	// Not under the gate: an apply that is committing holds the clock's row.
	if err := s.pool.QueryRow(ctx, `UPDATE synthetic_clock SET ticks = ticks + $1 WHERE id = 1 RETURNING ticks`, seconds).Scan(&n); err != nil {
		return "", err
	}
	var dropped []*dispatch
	s.gate.Lock()
	s.advanced += seconds
	s.flights.Range(func(k, _ any) bool {
		if d := k.(*dispatch); s.past(d) {
			dropped = append(dropped, d)
		}
		return true
	})
	s.gate.Unlock()
	for _, d := range dropped {
		d.drop()
	}
	for _, d := range dropped {
		select {
		case <-d.done:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return epoch.Add(time.Duration(n) * time.Second).Format("2006-01-02T15:04:05Z"), nil
}
