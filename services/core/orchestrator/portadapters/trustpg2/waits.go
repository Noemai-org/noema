package trustpg2

import (
	"context"
	"errors"

	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrWaitTime = errors.New("trustpg2: the stored wait names no readable time")

type Waits struct {
	Pool *pgxpool.Pool
}

func (w Waits) Until(ctx context.Context, tenantID, correlationID string) (_ time.Time, _ bool, _ error) {
	return
}
