package anchorstatus

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Queryer is the part of a database login the status read needs.
type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGSource reads record_verification_result. STUB: red commit.
type PGSource struct{ DB Queryer }

// Latest returns the newest stored result of the tenant.
func (PGSource) Latest(context.Context, string) (Record, bool, error) {
	return Record{}, false, errors.New("anchorstatus: not built")
}
