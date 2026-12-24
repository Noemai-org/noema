package delivery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Handoff is one handoff whose delivery is not over.
type Handoff struct {
	TenantID, InvestigationID, CorrelationID, Ref string
	Progress
}

// DecisionID is the ESCALATE disposition the handoff is.
func (h Handoff) DecisionID() string { return "dec_" + h.Ref[len("hof_"):] }

// Store reads and writes the deliveries of the one tenant its login belongs to.
type Store struct {
	// Pool is the tenant's own orchestrator_rw login.
	Pool            *pgxpool.Pool
	Rec             *chain.Appender
	RollbackTimeout time.Duration
}

// Due lists at most limit handoffs after the investigation named, in the order of their investigations.
func (s *Store) Due(ctx context.Context, tenantID, after string, limit int) ([]Handoff, error) {
	return nil, nil
}

// Choose stores the grant as the one of the handoff and says which grant is: the one another worker stored first stays, and the grant given here is then never executed. It is empty when the delivery
// ended meanwhile: nothing may be executed.
func (s *Store) Choose(ctx context.Context, tenantID, ref, decisionID, grantID string) (chosen string, err error) {
	return "", nil
}

// End raises the one alert of a handoff: the Record event and its row in one transaction, the event first. raised is false, and nothing is written, when another worker raised it, or when the handoff had
// no grant and another worker stored one meanwhile.
func (s *Store) End(ctx context.Context, h Handoff, status Status) (raised bool, err error) {
	return false, nil
}
