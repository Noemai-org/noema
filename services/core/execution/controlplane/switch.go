package controlplane

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Role is who the control-plane listener authenticated. The zero value is no role.
type Role int

const (
	// RoleVerify is the verification login (C-VERIFY): it may set a tenant's switch and never clear it.
	RoleVerify Role = iota + 1
	// RoleAdmin is a signed-in person (C-ADMIN): it may set and clear.
	RoleAdmin
)

// Caller is the authenticated identity of one control-plane request.
type Caller struct {
	Role        Role
	PrincipalID string
	// Person is set only when a signed-in person's own token authorised this act (UI-08; A2021, A2023): PrincipalID is then the verified subject's name (the Record names `operator:<id>`), and the one-time
	// ID of the action is spent in the same transaction as the change. A certificate alone has no Person.
	Person *Person
}

// Person is what a verified standard sign-in token gives the control plane: the one-time ID of the exact action the token was bound to.
type Person struct {
	TokenID string
}

// Errors of the control plane. Their text names no tenant, person or value (AGENT-13).
var (
	// ErrForbidden: the caller's role may not make this change. A refused clear is recorded as KILL_SWITCH_CLEAR_REFUSED.
	ErrForbidden = errors.New("controlplane: this caller may not make this change")
	// ErrCaller: the caller has no role or no principal. Nothing is written.
	ErrCaller = errors.New("controlplane: the caller is not identified")
	// ErrConfig: a missing part. There are no defaults (AGENT-16).
	ErrConfig = errors.New("controlplane: the control plane needs logins, an appender and a positive timeout")
	// ErrTokenReplayed: the one-time ID of the person's action was spent already. Nothing changed and nothing was written.
	ErrTokenReplayed = errors.New("controlplane: the one-time ID of this action has been used")
)

// Beginner starts a transaction on one tenant's admin emitter login.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Logins gives the admin emitter login of one tenant, and no other tenant's.
type Logins interface {
	For(tenantID string) (Beginner, error)
}

// Switch sets and clears tenants' kill switches.
type Switch struct {
	Logins   Logins
	Appender *chain.Appender
	Timeout  time.Duration
	// Clock is the time a person's one-time ID is spent at (INV-21). Required for a person's act and for nothing else.
	Clock clock.Clock
}

var (
	// personNameRe is the name part of an operator principal (the Record's `operator:<id>`), the same grammar as platform/principalid.
	personNameRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	// tokenIDRe is the stored shape of a once-only ID (migration 0082).
	tokenIDRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}\z`)
)

const (
	emitter       = "admin"
	eventChanged  = "KILL_SWITCH_CHANGED"
	eventSecurity = "SECURITY_EVENT"
	kindCleared   = "KILL_SWITCH_CLEARED"
	kindRefused   = "KILL_SWITCH_CLEAR_REFUSED"
)

// Set turns the tenant's switch on and records KILL_SWITCH_CHANGED naming the caller. The change and its event are one transaction: if the Record cannot take the event, the switch
// does not change (EC-E16). Setting an already set switch is allowed and recorded, with previous true.
func (s *Switch) Set(ctx context.Context, tenantID, correlationID string, c Caller) error {
	if err := s.check(c); err != nil {
		return err
	}
	return s.apply(ctx, tenantID, correlationID, c, true)
}

// Clear turns the tenant's switch off and records KILL_SWITCH_CHANGED and SECURITY_EVENT KILL_SWITCH_CLEARED in the same transaction. Only RoleAdmin may; any other caller
// gets ErrForbidden and SECURITY_EVENT KILL_SWITCH_CLEAR_REFUSED, and nothing changes. If the refusal cannot be recorded the caller gets both errors.
func (s *Switch) Clear(ctx context.Context, tenantID, correlationID string, c Caller) error {
	if err := s.check(c); err != nil {
		return err
	}
	if c.Role != RoleAdmin {
		werr := s.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
			return s.record(ctx, tx, tenantID, correlationID, c, eventSecurity, kindRefused, map[string]any{"role": roleName(c.Role), "requested": "clear"})
		})
		return errors.Join(ErrForbidden, werr)
	}
	return s.apply(ctx, tenantID, correlationID, c, false)
}

func (s *Switch) check(c Caller) error {
	if s == nil || s.Logins == nil || s.Appender == nil || s.Timeout <= 0 {
		return ErrConfig
	}
	if (c.Role != RoleVerify && c.Role != RoleAdmin) || c.PrincipalID == "" {
		return ErrCaller
	}
	if c.Person != nil {
		if s.Clock == nil {
			return ErrConfig
		}
		if c.Role != RoleAdmin || !personNameRe.MatchString(c.PrincipalID) || !tokenIDRe.MatchString(c.Person.TokenID) {
			return ErrCaller
		}
	}
	return nil
}

// spend records the one-time ID of a person's action in the transaction of the change. A second use is the primary key's unique violation, read as a replay. A caller with no Person spends nothing.
func (s *Switch) spend(ctx context.Context, tx pgx.Tx, c Caller) error {
	if c.Person == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `SELECT operator_token_spend_t($1, $2, $3)`, c.Person.TokenID, "operator:"+c.PrincipalID, s.Clock.Now().UTC().Truncate(time.Microsecond))
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &pg) && pg.Code == uniqueViolation:
		return ErrTokenReplayed
	}
	return fmt.Errorf("controlplane: the one-time ID could not be spent: %w", err)
}

// uniqueViolation is the SQLSTATE of a duplicate primary key.
const uniqueViolation = "23505"

// RecordClearRefused records that a release was asked for and refused, for a reason that is a closed word, and changes nothing (A2023: a certificate alone never restarts Noema). The refusal is
// SECURITY_EVENT KILL_SWITCH_CLEAR_REFUSED in its own transaction.
func (s *Switch) RecordClearRefused(ctx context.Context, tenantID, correlationID string, c Caller, reason string) error {
	if err := s.check(c); err != nil {
		return err
	}
	if !reasonRe.MatchString(reason) {
		return ErrCaller
	}
	return s.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		return s.record(ctx, tx, tenantID, correlationID, c, eventSecurity, kindRefused, map[string]any{"role": roleOf(c), "requested": "clear", "reason": reason})
	})
}

var reasonRe = regexp.MustCompile(`\A[A-Z][A-Z_]{0,39}\z`)

// apply moves the switch through the database function and appends the events, in one transaction of the tenant's admin login.
func (s *Switch) apply(ctx context.Context, tenantID, correlationID string, c Caller, on bool) error {
	return s.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		if err := s.spend(ctx, tx, c); err != nil {
			return err
		}
		var previous bool
		if err := tx.QueryRow(ctx, `SELECT kill_switch_apply_t($1)`, on).Scan(&previous); err != nil {
			return fmt.Errorf("controlplane: the switch could not be changed: %w", err)
		}
		payload := map[string]any{"kill_switch": on, "previous": previous, "role": roleOf(c)}
		if err := s.record(ctx, tx, tenantID, correlationID, c, eventChanged, "", payload); err != nil {
			return err
		}
		if !on {
			return s.record(ctx, tx, tenantID, correlationID, c, eventSecurity, kindCleared, map[string]any{"previous": previous, "role": roleOf(c)})
		}
		return nil
	})
}

func (s *Switch) record(ctx context.Context, tx pgx.Tx, tenantID, correlationID string, c Caller, eventType, kind string, payload map[string]any) error {
	actor := emitter // C-VERIFY is a service: no authenticated person, so the emitter's own identity
	switch {
	case c.Person != nil:
		actor = "operator:" + c.PrincipalID // the person the verified token names (INV-12)
	case c.Role == RoleAdmin:
		actor = "admin:" + c.PrincipalID
	}
	if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlationID, WrittenBy: emitter, Actor: actor, EventType: eventType, Kind: kind,
		ObjectRef: tenantID, Payload: payload}); err != nil {
		return fmt.Errorf("controlplane: the Record event could not be appended: %w", err)
	}
	return nil
}

// inTx runs f in one transaction of the tenant's own admin login and gives f the context with the configured deadline: the caller's may have none, and the Record refuses such an append. The transaction commits only when f succeeds.
func (s *Switch) inTx(ctx context.Context, tenantID string, f func(context.Context, pgx.Tx) error) (err error) {
	b, err := s.Logins.For(tenantID)
	if err != nil {
		return fmt.Errorf("controlplane: no admin login for the tenant: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("controlplane: begin: %w", err)
	}
	defer func() {
		if err != nil {
			rb, stop := context.WithTimeout(context.WithoutCancel(ctx), s.Timeout)
			defer stop()
			_ = tx.Rollback(rb) // the original error is the one that matters
		}
	}()
	if err = f(ctx, tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("controlplane: commit: %w", err)
	}
	return nil
}

// roleOf is the role the Record's payload names: a person's own act is OPERATOR, a certificate's is ADMIN or VERIFY.
func roleOf(c Caller) string {
	if c.Person != nil {
		return "OPERATOR"
	}
	return roleName(c.Role)
}

func roleName(r Role) string {
	if r == RoleAdmin {
		return "ADMIN"
	}
	return "VERIFY"
}
