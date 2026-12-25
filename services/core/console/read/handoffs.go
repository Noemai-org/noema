package read

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-004, REQ-TRU-010; INV-04, INV-12, AGENT-21; A1875, A2044, A2049, A2050): the handoffs of the console's own tenant, and how many wait. The handoffs are the
// handoff builder's (EXE-18): the list and the count are orchestrator/handoff/list, which read the ESCALATE decisions, the openings and Outcome's verification of the Record through the
// functions of migrations 0094 and 0101. This file adds no second handoff record, no query of its own and no write.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// HandoffPage is one page of handoffs, newest first, and the number of the tenant's handoffs that wait, both read in one transaction so they say one instant.
type HandoffPage struct {
	Rows    []list.Row
	Next    int64 // the cursor of the page after this one; 0 when there is none
	AsOf    time.Time
	Waiting int
}

// ErrBadPage is a page asked for with no clock, no size or a negative cursor.
var ErrBadPage = errors.New("read: the page is not valid")

// Handoffs reads a page of the login's own tenant's handoffs. With unopened, the ones an operator opened are left out. The tenant is the login's, never an argument (INV-12).
func (d *DB) Handoffs(ctx context.Context, clk clock.Clock, unopened bool, before int64, size int) (HandoffPage, error) {
	if clk == nil || size < 1 || before < 0 {
		return HandoffPage{}, ErrBadPage
	}
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return HandoffPage{}, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	p, err := list.Read(ctx, tx, clk, unopened, before, size)
	if err != nil {
		return HandoffPage{}, ErrUnavailable
	}
	n, err := list.Waiting(ctx, tx)
	if err != nil {
		return HandoffPage{}, ErrUnavailable
	}
	return HandoffPage{Rows: p.Rows, Next: p.Next, AsOf: p.AsOf, Waiting: n}, nil
}

// HandoffsWaiting is how many of the login's own tenant's handoffs wait to be opened: the number every page shows (A2050). It is the same count the list reads.
func (d *DB) HandoffsWaiting(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return 0, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	n, err := list.Waiting(ctx, tx)
	if err != nil {
		return 0, ErrUnavailable
	}
	return n, nil
}
