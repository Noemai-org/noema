package investigations

import (
	"context"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// LapseFacts reads what the Record holds of a waiting investigation.
type LapseFacts interface {
	FactsAt(ctx context.Context, tenantID string, state orchestrator.State, correlationID string) (in lapse.Investigation, question string, err error)
}

// Lapses applies the lapses of one tenant's investigations.
type Lapses struct {
	Store   *Store
	Machine *orchestrator.Machine
	Facts   LapseFacts
	Rule    lapse.Config
	Clock   clock.Clock
}

// Apply is not built yet (AMB-05).
func (l Lapses) Apply(context.Context, string, string, lapse.Action) (bool, error) { return false, nil }

// Resume is not built yet (AMB-05).
func (s *Store) Resume(_ context.Context, _ orchestrator.Session, _ *orchestrator.Machine, inv orchestrator.Investigation, _, _ string, _ int) (orchestrator.Investigation, error) {
	return inv, nil
}
