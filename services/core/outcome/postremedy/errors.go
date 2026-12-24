package postremedy

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// The SQLSTATEs the functions of migration 0064 raise. A refusal is classified by its code and by nothing else (the text is read by no one).
const (
	sqlIntegrity        = "23000" // integrity_constraint_violation: the slot, the grant, the window, the incident or the closing event is not what the function requires
	sqlUnique           = "23505"
	sqlMalformed        = "23514" // check_violation
	sqlNoPrivilege      = "42501"
	decisionKeyConstrnt = "post_remedy_watch_decision_key"
)

// refusal gives a database error its typed form. The cause is kept for the log; an error that is not a database error of a known code is wrapped as it is.
func refusal(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case sqlIntegrity:
			return fmt.Errorf("%w (SQLSTATE %s)", ErrRefused, pe.Code)
		case sqlNoPrivilege:
			return fmt.Errorf("%w (SQLSTATE %s)", ErrNoTenant, pe.Code)
		case sqlMalformed:
			return fmt.Errorf("%w (SQLSTATE %s)", ErrMalformed, pe.Code)
		case sqlUnique:
			// the cause is kept: isDecisionKey reads the constraint of a lost race
			return fmt.Errorf("%w (SQLSTATE %s): %w", ErrConflict, pe.Code, err)
		}
	}
	return fmt.Errorf("%sthe database refused the call: %w", errPrefix, err)
}

// isDecisionKey reports whether err is the uniqueness of one watch per decision: another delivery of the same open won the race.
func isDecisionKey(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == sqlUnique && pe.ConstraintName == decisionKeyConstrnt
}
