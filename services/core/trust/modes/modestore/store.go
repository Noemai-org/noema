package modestore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// ErrConfig is a missing part. There are no defaults (AGENT-16).
var ErrConfig = errors.New("modestore: the store needs logins, an appender, sources, a clock and a positive timeout")

const (
	emitter   = "admin"
	eventType = "CONFIG_CHANGED"
)

// Beginner starts a transaction on one tenant's admin emitter login.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Logins gives the admin emitter login of one tenant, and no other tenant's.
type Logins interface {
	For(tenantID string) (Beginner, error)
}

// Sources are what the caller knows about a capability beside the request. The operator names none of them. An error from any is a fault: nothing is written.
type Sources interface {
	// Caps are the highest mode the pack, the connector qualification tier and Trust policy each allow for the capability.
	Caps(ctx context.Context, tenantID, capabilityID string) (modes.Caps, error)
	// Governed is the committed capability evidence record or waiver of the capability, with the pack version, connector and tier it runs under now.
	Governed(ctx context.Context, tenantID, capabilityID string) (modes.GovernedBasis, error)
	// SyntheticTenant is true only for a tenant provisioned as synthetic. Every other tenant is real.
	SyntheticTenant(ctx context.Context, tenantID string) (bool, error)
}

// Store writes mode changes.
type Store struct {
	Logins   Logins
	Appender *chain.Appender
	Sources  Sources
	Clock    clock.Clock
	Timeout  time.Duration
}

// Result is an accepted change.
type Result struct {
	Config    modes.Config // the version now stored
	Prior     *modes.Config
	Direction modes.Direction
	Effective modes.Mode
	CappedBy  []modes.Cap
}

// Set is the one authenticated operator action. It returns the stored version, or a typed refusal of trust/modes (errors.Is(err, modes.ErrRefused)), or a fault. A refusal and a fault leave the
// capability's setting exactly as it was and write nothing, not even a Record event.
func (s *Store) Set(ctx context.Context, correlationID string, op modes.Operator, req modes.Request) (Result, error) {
	if s == nil || s.Logins == nil || s.Appender == nil || s.Sources == nil || s.Clock == nil || s.Timeout <= 0 {
		return Result{}, ErrConfig
	}
	if !chain.ValidTenantID(op.TenantID) {
		return Result{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator has no tenant"}
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	known, err := s.known(ctx, op.TenantID, req.CapabilityID)
	if err != nil {
		return Result{}, err
	}
	b, err := s.Logins.For(op.TenantID)
	if err != nil {
		return Result{}, fmt.Errorf("modestore: no admin login for the tenant: %w", err)
	}
	var res Result
	err = inTx(ctx, b, s.Timeout, func(tx pgx.Tx) error {
		var ferr error
		res, ferr = s.apply(ctx, tx, correlationID, op, req, known)
		return ferr
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}

type context_ struct {
	caps      modes.Caps
	basis     modes.GovernedBasis
	synthetic bool
}

// known reads the sources before the transaction opens, so no lock is held while a slow source answers.
func (s *Store) known(ctx context.Context, tenantID, capabilityID string) (context_, error) {
	caps, err := s.Sources.Caps(ctx, tenantID, capabilityID)
	if err != nil {
		return context_{}, fmt.Errorf("modestore: the caps could not be read: %w", err)
	}
	basis, err := s.Sources.Governed(ctx, tenantID, capabilityID)
	if err != nil {
		return context_{}, fmt.Errorf("modestore: the evidence could not be read: %w", err)
	}
	syn, err := s.Sources.SyntheticTenant(ctx, tenantID)
	if err != nil {
		return context_{}, fmt.Errorf("modestore: the tenant's class could not be read: %w", err)
	}
	return context_{caps: caps, basis: basis, synthetic: syn}, nil
}

func (s *Store) apply(ctx context.Context, tx pgx.Tx, correlationID string, op modes.Operator, req modes.Request, k context_) (Result, error) {
	prior, err := lockAndRead(ctx, tx, op.TenantID, req)
	if err != nil {
		return Result{}, err
	}
	var killed bool
	if err := tx.QueryRow(ctx, `SELECT capability_mode_kill_switch_t()`).Scan(&killed); err != nil {
		return Result{}, fmt.Errorf("modestore: the kill switch could not be read: %w", err)
	}
	now := s.Clock.Now().UTC().Truncate(time.Microsecond) // the database keeps microseconds: what is stored is what was judged
	out, err := modes.Decide(op, req, prior, modes.Context{Now: now, Caps: k.caps, SyntheticTenant: k.synthetic, KillSwitchOn: killed, Governed: k.basis})
	if err != nil {
		return Result{}, err
	}
	var prev int64
	if prior != nil {
		prev = prior.Version
	}
	n := out.Next
	var got int64
	if err := tx.QueryRow(ctx, `SELECT capability_mode_apply_t($1, $2, $3, $4, $5, $6, $7, $8, $9)`, n.CapabilityID, n.Segment, prev, n.ReadEnabled, string(n.WriteMode),
		nullTime(n.Window.NotBefore), nullTime(n.Window.NotAfter), n.ChangedBy, n.ChangedAt).Scan(&got); err != nil {
		return Result{}, fmt.Errorf("modestore: the setting could not be written: %w", err)
	}
	if got != n.Version {
		return Result{}, fmt.Errorf("modestore: the database stored version %d, not %d", got, n.Version)
	}
	if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: op.TenantID, CorrelationID: correlationID, WrittenBy: emitter, Actor: op.PrincipalID, EventType: eventType,
		ObjectRef: op.TenantID, Payload: payload(out, prior)}); err != nil {
		return Result{}, fmt.Errorf("modestore: the Record event could not be appended: %w", err)
	}
	return Result{Config: n, Prior: prior, Direction: out.Direction, Effective: out.Effective, CappedBy: out.CappedBy}, nil
}

// lockAndRead takes the capability's lock and returns its current setting, or nil.
func lockAndRead(ctx context.Context, tx pgx.Tx, tenantID string, req modes.Request) (*modes.Config, error) {
	var c modes.Config
	var write string
	var nb, na *time.Time
	err := tx.QueryRow(ctx, `SELECT o_version, o_read_enabled, o_write_mode, o_not_before, o_not_after, o_changed_by, o_changed_at FROM capability_mode_lock_t($1, $2)`, req.CapabilityID, req.Segment).
		Scan(&c.Version, &c.ReadEnabled, &write, &nb, &na, &c.ChangedBy, &c.ChangedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("modestore: the current setting could not be read: %w", err)
	}
	c.TenantID, c.CapabilityID, c.Segment, c.WriteMode = tenantID, req.CapabilityID, req.Segment, modes.WriteMode(write)
	if nb != nil {
		c.Window.NotBefore = nb.UTC()
	}
	if na != nil {
		c.Window.NotAfter = na.UTC()
	}
	c.ChangedAt = c.ChangedAt.UTC()
	return &c, nil
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC()
}

// payload is the CONFIG_CHANGED payload (contracts/schemas/mode-changed-payload.v1.json): who changed it, the setting before and after, the config version, the mode in force and the caps that held it.
func payload(out modes.Outcome, prior *modes.Config) map[string]any {
	by := make([]string, 0, len(out.CappedBy))
	for _, c := range out.CappedBy {
		by = append(by, string(c))
	}
	p := map[string]any{"schema_version": "1.0", "change": string(out.Direction), "capability_id": out.Next.CapabilityID, "segment": out.Next.Segment, "changed_by": out.Next.ChangedBy,
		"after": state(out.Next), "effective_mode": out.Effective.String(), "capped_by": by}
	if prior != nil {
		p["before"] = state(*prior)
	}
	return p
}

func state(c modes.Config) map[string]any {
	m := map[string]any{"read_enabled": c.ReadEnabled, "write_mode": string(c.WriteMode), "config_version": c.Version}
	if !c.Window.NotBefore.IsZero() {
		m["not_before"] = c.Window.NotBefore.UTC().Format(time.RFC3339Nano)
	}
	if !c.Window.NotAfter.IsZero() {
		m["not_after"] = c.Window.NotAfter.UTC().Format(time.RFC3339Nano)
	}
	return m
}

// inTx runs f in one transaction of the tenant's own admin login, with the configured deadline. The transaction commits only when f succeeds.
func inTx(ctx context.Context, b Beginner, timeout time.Duration, f func(pgx.Tx) error) (err error) {
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("modestore: begin: %w", err)
	}
	defer func() {
		if err != nil {
			rb, stop := context.WithTimeout(context.WithoutCancel(ctx), timeout)
			defer stop()
			_ = tx.Rollback(rb) // the original error is the one that matters
		}
	}()
	if err = f(tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("modestore: commit: %w", err)
	}
	return nil
}
