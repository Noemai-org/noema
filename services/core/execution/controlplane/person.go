package controlplane

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Person is what a verified sign-in token of a person gives the control plane (A2165, A2268): the token's once-only ID, which is spent in the transaction of the change, whether the token holds the
// permission to clear, and whether the sign-in is fresh. The zero value may clear nothing.
type Person struct {
	TokenID     string
	MayClear    bool
	FreshSignIn bool
}

// Refusals of a clear (A2268). Each is ErrForbidden, and each is on the Record with its reason.
var (
	// ErrPersonRequired: a certificate alone asked for the clear. It may stop Noema and never restart it.
	ErrPersonRequired = fmt.Errorf("%w: a clear needs a person's own sign-in", ErrForbidden)
	// ErrNotPermitted: the person's token does not hold the permission to clear.
	ErrNotPermitted = fmt.Errorf("%w: the person may not clear", ErrForbidden)
	// ErrStepUpRequired: the person's sign-in is not fresh.
	ErrStepUpRequired = fmt.Errorf("%w: a clear needs a fresh sign-in", ErrForbidden)
)

// ErrTokenReplayed: the once-only ID of the person's token was spent already. Nothing changed and nothing was written.
var ErrTokenReplayed = errors.New("controlplane: the person's token has been used")

// uniqueViolation is the SQLSTATE of a duplicate primary key.
const uniqueViolation = "23505"

var (
	// personNameRe is the name part of the Record's `operator:<id>`; tokenIDRe is the stored shape of a once-only ID (migration 0105).
	personNameRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	tokenIDRe    = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}\z`)
)

func (s *Switch) checkPerson(c Caller) error {
	switch {
	case c.Person == nil:
		return nil
	case s.Clock == nil:
		return ErrConfig
	case c.Role != RoleAdmin || !personNameRe.MatchString(c.PrincipalID) || !tokenIDRe.MatchString(c.Person.TokenID):
		return ErrCaller
	}
	return nil
}

// spend records the once-only ID of a person's token in the transaction of the change. A caller with no Person spends nothing.
func (s *Switch) spend(ctx context.Context, tx pgx.Tx, c Caller) error {
	if c.Person == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `SELECT operator_token_spend_t($1, $2, $3)`, c.Person.TokenID, actorOf(c), s.Clock.Now().UTC().Truncate(time.Microsecond))
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &pg) && pg.Code == uniqueViolation:
		return ErrTokenReplayed
	}
	return fmt.Errorf("controlplane: the person's token could not be spent: %w", err)
}

// mayClear says why a caller may not start again what was stopped, or nil (A2268). The check is here, behind every caller, so nothing inside the process clears without a person: the role alone is not enough.
func mayClear(c Caller) (reason string, err error) {
	switch {
	case c.Role != RoleAdmin:
		return "", ErrForbidden
	case c.Person == nil:
		return "PERSON_REQUIRED", ErrPersonRequired
	case !c.Person.MayClear:
		return "NOT_PERMITTED", ErrNotPermitted
	case !c.Person.FreshSignIn:
		return "STEP_UP_REQUIRED", ErrStepUpRequired
	}
	return "", nil
}

// refuseClear records a refused clear as SECURITY_EVENT KILL_SWITCH_CLEAR_REFUSED, with the reason as a closed word when there is one, and changes nothing: the person's token is not spent. It returns the refusal
// itself, or the refusal joined with the fault when the Record cannot take it.
func (s *Switch) refuseClear(ctx context.Context, tenantID, correlationID string, c Caller, refusal error, reason string, payload map[string]any) error {
	payload["requested"] = "clear"
	if reason != "" {
		payload["reason"] = reason
	}
	if werr := s.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		return s.record(ctx, tx, tenantID, correlationID, c, eventSecurity, kindRefused, payload)
	}); werr != nil {
		return errors.Join(refusal, werr)
	}
	return refusal
}

// actorOf is the Record's actor: the person a verified token names, the operator of a certificate, or the emitter itself for the verification service, which is no person (INV-12).
func actorOf(c Caller) string {
	switch {
	case c.Person != nil:
		return "operator:" + c.PrincipalID
	case c.Role == RoleAdmin:
		return "admin:" + c.PrincipalID
	}
	return emitter
}

// roleOf is the role the Record's payload names: a person's own act is OPERATOR, a certificate's is ADMIN or VERIFY.
func roleOf(c Caller) string {
	if c.Person != nil {
		return "OPERATOR"
	}
	return roleName(c.Role)
}
