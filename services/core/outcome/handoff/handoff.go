// Package handoff is Outcome's verification that a handoff arrived (EXE-18; REQ-TRU-010, REQ-VER-004, REQ-AUD-001; INV-04, INV-12, INV-30; A1869, A1879, A1891). A handoff whose own setting is the
// console arrived when an operator opened it and Outcome read that opening back; one whose own setting names a connector arrived when a receipt of a delivery step of that handoff has Outcome's ACHIEVED
// verdict. Nothing else counts: not a dispatch, not a receipt, not an HTTP answer. It moves no investigation and sends nothing.
package handoff

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

var ErrConfig = errors.New("outcome/handoff: the verifier is not configured")

// Report counts the handoffs one sweep verified.
type Report struct{ Opened, Delivered int }

// Verifier verifies the handoffs of the one tenant its login belongs to.
type Verifier struct {
	// Pool is the tenant's own outcome_rw login.
	Pool *pgxpool.Pool
	Rec  *chain.Appender
	// Delivers are the capabilities the pack binds to the delivery of a handoff. An achieved verdict of any other step of a handoff is no delivery.
	Delivers        []string
	RollbackTimeout time.Duration
}

// SweepDue verifies at most limit handoffs of each basis.
func (v *Verifier) SweepDue(ctx context.Context, tenantID string, limit int) (Report, error) {
	return Report{}, errors.New("outcome/handoff: not built")
}
