package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// FindingStore implements effectfinding.Store on PostgreSQL.
type FindingStore struct {
	Pool            *pgxpool.Pool
	Reader          chain.Queryer
	Rec             *chain.Appender
	RollbackTimeout time.Duration
}

var _ effectfinding.Store = (*FindingStore)(nil)

var errFindingNotBuilt = errors.New(errPrefix + "the finding store is not built")

// Find returns the finding already on the Record for a read.
func (s *FindingStore) Find(ctx context.Context, tenantID, correlationID, readID string) (effectfinding.Recorded, bool, error) {
	return effectfinding.Recorded{}, false, errFindingNotBuilt
}

// Record appends the finding and records the slot finding in one transaction.
func (s *FindingStore) Record(ctx context.Context, w effectfinding.Write) (effectfinding.Recorded, error) {
	return effectfinding.Recorded{}, errFindingNotBuilt
}
