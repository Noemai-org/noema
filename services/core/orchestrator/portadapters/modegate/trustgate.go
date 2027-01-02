package modegate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// ErrConfig is a missing part. There are no defaults (AGENT-16).
var ErrConfig = errors.New("modegate: a gate needs its sources and a clock")

// CapSource gives the three caps of one capability. It runs on the caller's transaction, so the read is the tenant's own and consistent with the decision being written.
type CapSource interface {
	Caps(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Caps, error)
}

// Confirmations says how a step was confirmed. An empty confirmation event is no confirmation. An event that is not an ACCEPT of a request of the tenant is no confirmation either.
type Confirmations interface {
	Path(ctx context.Context, tx pgx.Tx, tenantID, confirmationEventID string) (modes.Path, error)
}

// TrustGate is recorder.ModeGate over Trust's own transaction.
type TrustGate struct {
	caps  CapSource
	confs Confirmations
	clock clock.Clock
}

var (
	_ recorder.ModeGate   = (*TrustGate)(nil)
	_ recorder.ModeReader = (*TrustGate)(nil)
)

// NewTrustGate builds the gate with the database's own account of how a step was confirmed (SQLConfirmations).
func NewTrustGate(caps CapSource, clk clock.Clock) (*TrustGate, error) {
	return NewTrustGateWith(caps, SQLConfirmations{}, clk)
}

// NewTrustGateWith builds the gate with another source of how a step was confirmed (a test's).
func NewTrustGateWith(caps CapSource, confs Confirmations, clk clock.Clock) (*TrustGate, error) {
	if caps == nil || confs == nil || clk == nil {
		return nil, ErrConfig
	}
	return &TrustGate{caps: caps, confs: confs, clock: clk}, nil
}

// SQLConfirmations reads the confirmation event of the step from the tenant's own tables, in the Writer's transaction: it is Confirmed only for an ACCEPT answer of a request of the same tenant, and
// NamedApprover only when that request's approver requirement is not SELF, that is `ROLE:<role>` or MAKER_CHECKER. The requester's own confirmation of intent (SELF) is not an approval (SoT §39: three
// confirmations, kept separate).
type SQLConfirmations struct{}

// Path implements Confirmations.
func (SQLConfirmations) Path(ctx context.Context, tx pgx.Tx, tenantID, eventID string) (modes.Path, error) {
	if eventID == "" {
		return modes.Path{}, nil
	}
	var requirement string
	err := tx.QueryRow(ctx, `SELECT q.requirement FROM confirmation_answer a JOIN confirmation_request q ON q.tenant_id = a.tenant_id AND q.confirmation_request_id = a.confirmation_request_id
		WHERE a.tenant_id = $1 AND a.confirmation_event_id = $2 AND a.response = 'ACCEPT'`, tenantID, eventID).Scan(&requirement)
	if errors.Is(err, pgx.ErrNoRows) {
		return modes.Path{}, nil
	}
	if err != nil {
		return modes.Path{}, fmt.Errorf("modegate: the confirmation could not be read: %w", err)
	}
	return modes.Path{Confirmed: true, NamedApprover: requirement != confirm.RequirementSelf}, nil
}

// Authorize implements recorder.ModeGate.
func (g *TrustGate) Authorize(ctx context.Context, tx pgx.Tx, s recorder.ModeStep) (modes.Binding, error) {
	if g == nil || g.caps == nil || g.confs == nil || g.clock == nil {
		return modes.Binding{}, ErrConfig
	}
	caps, err := g.caps.Caps(ctx, tx, s.TenantID, s.CapabilityID)
	if err != nil {
		return modes.Binding{}, fmt.Errorf("modegate: the caps could not be read: %w", err)
	}
	path, err := g.confs.Path(ctx, tx, s.TenantID, s.ConfirmationEventID)
	if err != nil {
		return modes.Binding{}, err
	}
	cfg, err := currentConfig(ctx, tx, s.TenantID, s.CapabilityID, "")
	if err != nil {
		return modes.Binding{}, err
	}
	if err := g.recorded(ctx, tx, cfg, caps); err != nil {
		return modes.Binding{}, err
	}
	return modes.AuthorizeStep(cfg, caps, path, g.clock.Now())
}

// Mode implements recorder.ModeReader (A2026): the mode in force for the capability, the setting after the caps and the window, on the caller's transaction (the tenant's own read). configured is false
// when the capability has no setting, which is inactive: there is no mode to record, and nothing here defaults one.
func (g *TrustGate) Mode(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Mode, bool, error) {
	if g == nil || g.caps == nil || g.clock == nil {
		return modes.Off, false, ErrConfig
	}
	cfg, err := currentConfig(ctx, tx, tenantID, capabilityID, "")
	if err != nil {
		return modes.Off, false, err
	}
	if cfg == nil {
		return modes.Off, false, nil
	}
	caps, err := g.caps.Caps(ctx, tx, tenantID, capabilityID)
	if err != nil {
		return modes.Off, false, fmt.Errorf("modegate: the caps could not be read: %w", err)
	}
	eff, _ := modes.Effective(cfg.Active(g.clock.Now()), caps)
	return eff, true, nil
}

var _ recorder.HandoffModes = (*TrustGate)(nil)

// ModeInForce implements recorder.HandoffModes: the lowest of the setting now and the caps, by the same rules as Authorize. A capability with no setting is inactive: OFF. It allows nothing.
// An empty capability asks for the mode of a handoff that is about none; see tenantInForce.
func (g *TrustGate) ModeInForce(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Mode, error) {
	if g == nil || g.caps == nil || g.clock == nil {
		return modes.Off, ErrConfig
	}
	if capabilityID == "" {
		return g.tenantInForce(ctx, tx, tenantID)
	}
	caps, err := g.caps.Caps(ctx, tx, tenantID, capabilityID)
	if err != nil {
		return modes.Off, fmt.Errorf("modegate: the caps could not be read: %w", err)
	}
	cfg, err := currentConfig(ctx, tx, tenantID, capabilityID, "")
	if err != nil || cfg == nil {
		return modes.Off, err
	}
	if err := g.recorded(ctx, tx, cfg, caps); err != nil {
		return modes.Off, err
	}
	m, _ := modes.Effective(cfg.Active(g.clock.Now()), caps)
	return m, nil
}

// tenantInForce is the mode of a handoff that is about no capability (an unclear target, an outage before a plan): ASSISTED when one of the tenant's capabilities at least is in force at ASSISTED or GOVERNED, else
// SHADOW, and never GOVERNED. The Architect confirmed it (A2121). Every setting is read, so one that cannot be is an error whatever the others say.
func (g *TrustGate) tenantInForce(ctx context.Context, tx pgx.Tx, tenantID string) (modes.Mode, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT capability_id FROM capability_mode_config WHERE tenant_id = $1 AND segment = '' ORDER BY capability_id`, tenantID)
	if err != nil {
		return modes.Off, fmt.Errorf("modegate: the tenant's mode settings could not be read: %w", err)
	}
	set, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return modes.Off, fmt.Errorf("modegate: the tenant's mode settings could not be read: %w", err)
	}
	answer := modes.Shadow
	for _, id := range set {
		m, err := g.ModeInForce(ctx, tx, tenantID, id)
		if err != nil {
			return modes.Off, err
		}
		if m >= modes.Assisted {
			answer = modes.Assisted
		}
	}
	return answer, nil
}

// Bind implements recorder.ModeGate: the binding of one grant, in the grant's own transaction. The database refuses a version that does not exist for the tenant and capability, and a second binding.
func (g *TrustGate) Bind(ctx context.Context, tx pgx.Tx, tenantID, grantID string, b modes.Binding) error {
	if b.TenantID != tenantID {
		return fmt.Errorf("modegate: the binding is not this tenant's")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ($1, $2, $3, $4, $5, $6)`,
		tenantID, grantID, b.CapabilityID, b.Segment, b.ConfigVersion, b.Effective.String()); err != nil {
		return fmt.Errorf("modegate: the binding could not be stored: %w", err)
	}
	return nil
}

// Querier is what a gate needs to read: the caller's transaction or the tenant's own pool.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// currentConfig is the latest version of the capability's setting, or nil when it has none. The read is the tenant's own: row security binds it to the login's tenant.
func currentConfig(ctx context.Context, q Querier, tenantID, capabilityID, segment string) (*modes.Config, error) {
	var c modes.Config
	var write string
	var nb, na *time.Time
	err := q.QueryRow(ctx, `SELECT config_version, read_enabled, write_mode, not_before, not_after, changed_by, changed_at FROM capability_mode_config
		WHERE tenant_id = $1 AND capability_id = $2 AND segment = $3 ORDER BY config_version DESC LIMIT 1`, tenantID, capabilityID, segment).
		Scan(&c.Version, &c.ReadEnabled, &write, &nb, &na, &c.ChangedBy, &c.ChangedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("modegate: the mode setting could not be read: %w", err)
	}
	c.TenantID, c.CapabilityID, c.Segment, c.WriteMode, c.ChangedAt = tenantID, capabilityID, segment, modes.WriteMode(write), c.ChangedAt.UTC()
	if nb != nil {
		c.Window.NotBefore = nb.UTC()
	}
	if na != nil {
		c.Window.NotAfter = na.UTC()
	}
	return &c, nil
}
