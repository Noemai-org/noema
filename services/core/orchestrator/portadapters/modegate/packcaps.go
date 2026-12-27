package modegate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// PolicyModeCap is the Trust policy's cap on a capability's mode. Trust policy has no per-capability mode ceiling today (status/TRU-21.md, OPEN O-1), so it is GOVERNED, which adds no restriction: every action is
// still decided by the policy itself. It is one value, read by the grant path (cmd/core) and by the control plane's caps (cmd/ops), so the cap an operator is told and the cap the gate enforces are one. A Founder
// decision that gives policy a ceiling replaces this line and nothing else.
const PolicyModeCap = modes.Governed

// Registry is the pack's capability registry as the gate needs it (execution/registry.Registry is one): whether the pack registers a capability as callable, and whether it prohibits it.
type Registry interface {
	Registered(id string) bool
	IsProhibited(id string) bool
}

// GovernedBinding names the connector and command whose qualification places a governed write at a tier (the descriptor's `adapter_binding`, REQ-EXE-010). ok is false for a capability that is not a
// governed write, which has no connector qualification and so no tier cap.
type GovernedBinding func(capabilityID string) (connectorRef, command string, ok bool)

// PackCaps is the CapSource of the composition.
//
//   - Pack: the pack registers the capability as callable and does not prohibit it: GOVERNED; otherwise OFF. The pack has no field for a lower per-capability ceiling (status/TRU-21.md, OPEN); a write
//     the pack registers is bounded by its descriptor, which E5 and E7 enforce. A pack that does not hand over to the console caps every write at ASSISTED (A1996; the console is the only destination, A2046), and so does a tenant that chose no destination for the capability (A2121): GOVERNED has nobody to hand over to. The cap holds a
//     setting stored before that rule too, at every grant, and it is named (`capped_by` PACK), with the reason (Caps.Hold), so the setting is not lowered in silence (SoT §39).
//   - Tier: a governed write is capped by the newest qualification of its connector command, as TierCap reads it (A: GOVERNED, B: ASSISTED, otherwise SHADOW; none or expired: SHADOW). The tier is read in the
//     caller's transaction from the stored column, unverified here: Execution verifies the signed record at E7 (REQ-EXE-010, INV-34) and is the authority at dispatch, so a forged row can lower a grant's path
//     and never lift a write past the tier gate. A write that is not a governed write has no tier cap: GOVERNED.
//   - Policy: the composition's explicit PolicyCap. Trust policy has no per-capability mode ceiling (status/TRU-21.md, OPEN); every action is still decided by the policy itself.
type PackCaps struct {
	packRef   string
	registry  Registry
	governed  GovernedBinding
	handsOver bool
	policyCap modes.Mode
	clock     clock.Clock
}

var _ CapSource = (*PackCaps)(nil)

// NewPackCaps builds the source. packRef is the loaded pack, `<pack id>@<version>`. handoff is what the pack declares (packdoc.HandoffOf), or nil. Every part is required, and policyCap is the composition's value, never a default of this package.
func NewPackCaps(packRef string, r Registry, governed GovernedBinding, handoff *packdoc.Handoff, policyCap modes.Mode, clk clock.Clock) (*PackCaps, error) {
	if packRef == "" || r == nil || governed == nil || clk == nil || policyCap < modes.Off || policyCap > modes.Governed {
		return nil, ErrConfig
	}
	return &PackCaps{packRef: packRef, registry: r, governed: governed, handsOver: handoff != nil && handoff.Console, policyCap: policyCap, clock: clk}, nil
}

// Caps implements CapSource: the qualification is read in the caller's transaction, from the tenant's own table.
func (p *PackCaps) Caps(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Caps, error) {
	return p.CapsWith(ctx, capabilityID, func(ctx context.Context, connector, command string) (string, time.Time, bool, error) {
		var tier string
		var validUntil time.Time
		err := tx.QueryRow(ctx, `SELECT tier, valid_until FROM connector_qualification WHERE tenant_id = $1 AND connector_id = $2 AND command = $3 ORDER BY qualified_at DESC LIMIT 1`,
			tenantID, connector, command).Scan(&tier, &validUntil)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", time.Time{}, false, nil
		}
		if err != nil {
			return "", time.Time{}, false, fmt.Errorf("modegate: the connector qualification could not be read: %w", err)
		}
		return tier, validUntil, true, nil
	}, func(ctx context.Context, capability string) (settings.Destination, error) {
		s, err := settings.InForce(ctx, tx, capability)
		if errors.Is(err, settings.ErrNone) {
			return "", nil
		}
		return s.Destination, err
	})
}

// TierReader reads the newest qualification of a connector command for one tenant: its tier and the end of its validity. found is false when the tenant has none. The caller binds the tenant.
type TierReader func(ctx context.Context, connectorRef, command string) (tier string, validUntil time.Time, found bool, err error)

// DestinationReader reads where the tenant's handoffs of a capability go: the capability's own choice, or else the tenant's default. It is empty when there is neither. The caller binds the tenant.
type DestinationReader func(ctx context.Context, capabilityID string) (settings.Destination, error)

// CapsWith is Caps with another way to read the qualification and the destination (TRU-22: the control plane reads them through its own login's functions, as the grant path reads them through Trust's). The rules are the
// same: one place states them.
func (p *PackCaps) CapsWith(ctx context.Context, capabilityID string, read TierReader, destination DestinationReader) (modes.Caps, error) {
	if p == nil || p.registry == nil || p.governed == nil || p.clock == nil || read == nil || destination == nil {
		return modes.Caps{}, ErrConfig
	}
	caps := modes.Caps{Policy: p.policyCap, PackVersion: p.packRef}
	if p.registry.Registered(capabilityID) && !p.registry.IsProhibited(capabilityID) {
		hold, err := p.hold(ctx, capabilityID, destination)
		if err != nil {
			return modes.Caps{}, err
		}
		if caps.Pack, caps.Hold = modes.Governed, hold; hold != "" {
			caps.Pack = modes.Assisted
		}
	}
	connector, command, isGoverned := p.governed(capabilityID)
	if !isGoverned {
		caps.Tier = modes.Governed
		return caps, nil
	}
	tier, validUntil, found, err := read(ctx, connector, command)
	if err != nil {
		return modes.Caps{}, err
	}
	if !found {
		caps.Tier = modes.TierCap("", false)
		return caps, nil
	}
	caps.Tier = modes.TierCap(tier, p.clock.Now().Before(validUntil))
	return caps, nil
}

// hold says why nobody can be handed a matter of the capability, or nothing. The console is the one destination (A2043).
func (p *PackCaps) hold(ctx context.Context, capabilityID string, destination DestinationReader) (modes.HoldReason, error) {
	if !p.handsOver {
		return modes.HoldNoHandoff, nil
	}
	d, err := destination(ctx, capabilityID)
	if err != nil {
		return "", fmt.Errorf("modegate: the tenant's handoff destination could not be read: %w", err)
	}
	if d != settings.ConsoleOnly {
		return modes.HoldNoDestination, nil
	}
	return "", nil
}
