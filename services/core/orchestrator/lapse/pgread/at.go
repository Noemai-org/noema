package pgread

import (
	"context"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
)

// WaitingRow is one waiting investigation and the version its row has.
type WaitingRow struct {
	InvestigationID string
	Version         int64
}

// FactsAt is not built yet (AMB-05).
func (r Reader) FactsAt(context.Context, string, orchestrator.State, string) (lapse.Investigation, string, error) {
	return lapse.Investigation{}, "", nil
}

// WaitingAt is not built yet (AMB-05).
func (r Reader) WaitingAt(context.Context, string) ([]WaitingRow, error) { return nil, nil }
