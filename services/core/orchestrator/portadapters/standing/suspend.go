package standing

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

// PermissionPrincipalSuspend is the one permission that lets an operator suspend a principal. It is its own permission, an exact match: not the mode permission, not an approver's right.
const PermissionPrincipalSuspend = "principal.suspend"

var (
	operatorRe  = regexp.MustCompile(`^operator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	principalRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:@-]{0,127}$`)
)

// SuspendedEvent is what the Record is told: who suspended whom, in which tenant, under which correlation.
type SuspendedEvent struct {
	TenantID      string
	CorrelationID string
	PrincipalID   string    // the suspended principal
	By            string    // "operator:<id>", from the verified operator identity
	At            time.Time // the database's time on the row (A1836)
}

// Recorder appends the Record event of a suspension in the transaction the Suspender passes it, so the row and the event commit together or not at all (PERD 32.4, EC-E16). A Recorder is required:
// no existing event kind carries a suspension without a contract change (status/TRU-24.md, the request for EL), so none is built here and the route that would call Suspend is not mounted.
type Recorder interface {
	PrincipalSuspended(ctx context.Context, tx pgx.Tx, e SuspendedEvent) error
}

// Suspender is the one operator action that suspends a principal: one operator, no second approver, one Record event.
type Suspender struct {
	logins   modestore.Logins
	recorder Recorder
	timeout  time.Duration
}

// NewSuspender builds the Suspender. Every part is required. It takes no clock: the time of a suspension is the database's, written by principal_suspend_t (migration 0100, A1836).
func NewSuspender(logins modestore.Logins, r Recorder, timeout time.Duration) (*Suspender, error) {
	if absent(logins) || absent(r) || timeout <= 0 {
		return nil, ErrConfig
	}
	return &Suspender{logins: logins, recorder: r, timeout: timeout}, nil
}

// Suspension is the result of Suspend. Newly is false when the principal was suspended already: nothing was written then, and no second event.
type Suspension struct {
	TenantID    string
	PrincipalID string
	Newly       bool
	At          time.Time
}

// Suspend suspends a principal of the operator's own tenant. The operator is the verified one (every member of it comes from the verified token, INV-12); it needs the exact permission and a tenant.
// The row and the Record event are written in one transaction on the tenant's own admin login: a failed append suspends nobody.
func (s *Suspender) Suspend(ctx context.Context, correlationID string, op modes.Operator, principalID string) (Suspension, error) {
	if s == nil {
		return Suspension{}, ErrConfig
	}
	if !operatorRe.MatchString(op.PrincipalID) || op.TenantID == "" || !slices.Contains(op.Permissions, PermissionPrincipalSuspend) {
		return Suspension{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not suspend a principal"}
	}
	if !principalRe.MatchString(principalID) {
		return Suspension{}, &modes.Refusal{Code: modes.CodeInvalid, Reason: "the principal is not an identifier"}
	}
	if !chain.ValidTenantID(op.TenantID) {
		return Suspension{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator has no tenant"}
	}
	b, err := s.logins.For(op.TenantID)
	if err != nil {
		return Suspension{}, fmt.Errorf("standing: no admin login for the tenant: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return Suspension{}, fmt.Errorf("standing: begin: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			rb, stop := context.WithTimeout(context.WithoutCancel(ctx), s.timeout)
			defer stop()
			_ = tx.Rollback(rb)
		}
	}()
	// The function takes the principal only: who suspended is the login and when is the database's now(), so the caller can forge neither (A1836). The verified operator is named in the Record event.
	var newly bool
	var at time.Time
	if err := tx.QueryRow(ctx, `SELECT o_newly, o_at FROM principal_suspend_t($1)`, principalID).Scan(&newly, &at); err != nil {
		return Suspension{}, fmt.Errorf("standing: the suspension could not be written: %w", err)
	}
	if newly {
		if err := s.recorder.PrincipalSuspended(ctx, tx, SuspendedEvent{TenantID: op.TenantID, CorrelationID: correlationID, PrincipalID: principalID, By: op.PrincipalID, At: at.UTC()}); err != nil {
			return Suspension{}, fmt.Errorf("standing: the Record event could not be appended: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Suspension{}, fmt.Errorf("standing: commit: %w", err)
	}
	committed = true
	return Suspension{TenantID: op.TenantID, PrincipalID: principalID, Newly: newly, At: at.UTC()}, nil
}
