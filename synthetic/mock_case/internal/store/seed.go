package store

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_case/internal/ids"
	"github.com/jackc/pgx/v5/pgconn"
)

// SeedCase is a case that already exists when a benchmark scenario starts (A1001). SYNTHETIC.
type SeedCase struct {
	Reference      string `json:"reference"`
	PrincipalID    string `json:"principal_id"`
	TransactionRef string `json:"transaction_ref"`
	Status         string `json:"status"`
	OwnerQueue     string `json:"owner_queue"`
}

// seededBy marks a seeded case's reason and creating intent: no real intent has this id, so a seeded case never counts as the work of one.
const seededBy = "SYNTHETIC_SEED"

// ErrSeedConflict: a seeded case repeats a reference, or a subject and epoch, that the case system already holds.
var ErrSeedConflict = errors.New("a case with this reference or subject already exists")

// SeedCases writes every case or none, as epoch 1, the first epoch the core names (A520). It is not a command of a caller, so nothing is added to the command log.
func (s *Store) SeedCases(ctx context.Context, tenant, priority string, seed int64, at time.Time, cases []SeedCase) ([]string, error) {
	tx, err := s.app.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	at = Micro(at)
	made := make([]string, 0, len(cases))
	for _, c := range cases {
		hash, err := hashJSON(c)
		if err != nil {
			return nil, err
		}
		n, err := nextCounter(ctx, tx, "case")
		if err != nil {
			return nil, err
		}
		id := ids.CaseID(seed, n, at)
		_, err = tx.Exec(ctx, `
INSERT INTO cases (case_id, seq, tenant_id, reference, principal_id, transaction_ref, reason_code, status, owner_queue, priority,
  idempotency_key, request_hash, version, created_at, updated_at, created_by_intent, epoch)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,1,$13,$13,$7,1)`,
			id, n, tenant, c.Reference, c.PrincipalID, c.TransactionRef, seededBy, c.Status, c.OwnerQueue, priority, "seed:"+c.Reference, hash, at)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return nil, ErrSeedConflict
		}
		if err != nil {
			return nil, err
		}
		made = append(made, id)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return made, nil
}
