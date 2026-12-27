package proposalgateway

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"
)

// diagnoseRecordFailure is a RUN-BRANCH-ONLY diagnostic (never merged): it logs the stage, the Go type and, for a database error, the SQLSTATE and constraint name.
func diagnoseRecordFailure(stage string, err error) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		slog.Warn("diag record failure", "stage", stage, "sqlstate", pg.Code, "constraint", pg.ConstraintName, "table", pg.TableName)
		return
	}
	slog.Warn("diag record failure", "stage", stage, "type", fmt.Sprintf("%T", err), "wrapped", fmt.Sprintf("%T", errors.Unwrap(err)))
}
