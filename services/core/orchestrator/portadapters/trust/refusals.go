package trustport

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// RefusalAdapter records a refusal at T1 that has no admitted intent (A2156, Interim; TRU-14). Not built yet: it records nothing.
type RefusalAdapter struct{ begin TxBeginner }

// RefusalConfig builds a RefusalAdapter.
type RefusalConfig struct {
	Begin     TxBeginner
	Appender  *chain.Appender
	IDs       chain.IDSource
	TxTimeout time.Duration
	Uncounted func(tenantID string, cause error)
}

// NewRefusalAdapter builds the adapter.
func NewRefusalAdapter(c RefusalConfig) (*RefusalAdapter, error) {
	return &RefusalAdapter{begin: c.Begin}, nil
}

// RecordRefusal implements intake.Refusals.
func (a *RefusalAdapter) RecordRefusal(context.Context, intake.RefusalRequest) error { return nil }

// SweepDue closes the ended periods of the tenant.
func (a *RefusalAdapter) SweepDue(context.Context, string, int) error { return nil }
