package memory

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// recordObservation is the one write path operational memory has (migration 0021): the database names the tenant from the login and refuses free text.
const recordObservation = `SELECT public.memory_observation_record($1, $2, $3, $4::jsonb, $5, $6::timestamptz, $7, $8)`

// Execer is one connection, opened with a login that may call the write path.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Record stores one observation as data (REQ-MEM-001). It judges nothing and returns nothing of what is stored: no runtime role may read memory. The bench-only cmd/memoryrecorder is its one caller.
func Record(ctx context.Context, db Execer, o contracts.MemoryObservationV2) error {
	observed, err := json.Marshal(o.Observation)
	if err != nil {
		return fmt.Errorf("memory: encode the observation: %w", err)
	}
	if _, err := db.Exec(ctx, recordObservation, string(o.MemoryId), string(o.Kind), o.SubjectRef, string(observed), string(o.SourceCorrelationId), string(o.ObservedAt), o.RecordedBy, o.ProvenanceRef); err != nil {
		return fmt.Errorf("memory: record: %w", err)
	}
	return nil
}
