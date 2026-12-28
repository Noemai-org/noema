package outcomee2e_test

// PLT-12 (REQ-TST-007, REQ-TST-008, REQ-OPS-002): helpers of the named failure tests and the drills. Every fault here is the real component's own: a database login that cannot
// connect, a table lock that stalls the Record, a fault of the target or of the wire to it, a credential the target refuses. Nothing is a stub that returns an error. SYNTHETIC (AGENT-25).

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// eventCounts is the number of Record events of each type the tenant's chain holds.
func (s *stack) eventCounts(t *testing.T) map[string]int {
	t.Helper()
	m := map[string]int{}
	for _, e := range s.eventTypes(t) {
		m[e]++
	}
	return m
}

// wantEvents fails unless the chain holds exactly the listed counts of the listed types (types not listed are not checked).
func wantEvents(t *testing.T, when string, got map[string]int, want map[string]int) {
	t.Helper()
	var bad []string
	for typ, n := range want {
		if got[typ] != n {
			bad = append(bad, fmt.Sprintf("%s=%d want %d", typ, got[typ], n))
		}
	}
	if len(bad) > 0 {
		t.Fatalf("%s: Record events %s (all: %v)", when, strings.Join(bad, ", "), got)
	}
}

// cutLogin makes the database refuse the login role the way a failed or unreachable database does to that caller: the role may not log in and every session it holds is ended.
// The returned function lets it in again. It is the real server's refusal, not an injected error.
func (s *stack) cutLogin(t *testing.T, role string) (restore func()) {
	t.Helper()
	q := pgx.Identifier{role}.Sanitize()
	if _, err := s.admin.Exec(bg(t), `ALTER ROLE `+q+` NOLOGIN`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.admin.Exec(bg(t), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = $1`, role); err != nil {
		t.Fatal(err)
	}
	restored := false
	restore = func() {
		if restored {
			return
		}
		restored = true
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := s.admin.Exec(c, `ALTER ROLE `+q+` LOGIN`); err != nil {
			t.Errorf("let %s log in again: %v", role, err)
		}
	}
	t.Cleanup(restore)
	return restore
}

// stallRecord stalls every append to the Record, the way a Record store that has stopped answering does: another session holds the table's strongest lock. The returned function
// ends the stall.
func (s *stack) stallRecord(t *testing.T) (release func()) {
	t.Helper()
	conn, err := s.admin.Acquire(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(bg(t))
	if err != nil {
		conn.Release()
		t.Fatal(err)
	}
	if _, err := tx.Exec(bg(t), `LOCK TABLE record_event IN ACCESS EXCLUSIVE MODE`); err != nil {
		_ = tx.Rollback(bg(t))
		conn.Release()
		t.Fatal(err)
	}
	released := false
	release = func() {
		if released {
			return
		}
		released = true
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = tx.Rollback(c)
		conn.Release()
	}
	t.Cleanup(release)
	return release
}

// swapped is the core's connector with one switch: while revoked, it sends every call with a credential the target does not know (the other connector), as a core would after its credential was revoked
// at the target. The target's refusal is real: the ledger answers 401 to a credential it does not hold.
type swapped struct {
	good, bad connector
	revoked   func() bool
}

func (c swapped) pick() connector {
	if c.revoked() {
		return c.bad
	}
	return c.good
}
func (c swapped) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	return c.pick().Apply(ctx, req)
}
func (c swapped) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	return c.pick().ReadState(ctx, req)
}

// withRevocable is the controller over a connector whose credential the ledger stops accepting while revoked answers true.
func (s *stack) withRevocable(t testing.TB, revoked func() bool) controller.Controller {
	t.Helper()
	dir := t.TempDir()
	read, write := writeSecret(t, dir, "revoked_read", randomHex(t)), writeSecret(t, dir, "revoked_write", randomHex(t))
	return s.withConnector(swapped{good: s.conn, bad: newConnector(t, s.tg.URL, read, write), revoked: revoked})
}

// wallNow and wallSince are the real time, read through platform/clock as every core file must (INV-21), for the one thing these tests measure in real time: how long a recovery took.
// Every decision in the stack under test is made on the simulated clock.
func wallNow() time.Time { return clock.System{}.Now() }

func wallSince(start time.Time) time.Duration { return wallNow().Sub(start) }
