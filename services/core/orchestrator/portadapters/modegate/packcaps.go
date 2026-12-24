package modegate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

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
//     the pack registers is bounded by its descriptor, which E5 and E7 enforce.
//   - Tier: a governed write is capped by the newest qualification of its connector command, as TierCap reads it (A: GOVERNED, B: ASSISTED, otherwise SHADOW; none or expired: SHADOW). The tier is read in the
//     caller's transaction from the stored column, unverified here: Execution verifies the signed record at E7 (REQ-EXE-010, INV-34) and is the authority at dispatch, so a forged row can lower a grant's path
//     and never lift a write past the tier gate. A write that is not a governed write has no tier cap: GOVERNED.
//   - Policy: the composition's explicit PolicyCap. Trust policy has no per-capability mode ceiling (status/TRU-21.md, OPEN); every action is still decided by the policy itself.
type PackCaps struct {
	registry  Registry
	governed  GovernedBinding
	policyCap modes.Mode
	clock     clock.Clock
}

var _ CapSource = (*PackCaps)(nil)

// NewPackCaps builds the source. Every part is required, and policyCap is the composition's value, never a default of this package.
func NewPackCaps(r Registry, governed GovernedBinding, policyCap modes.Mode, clk clock.Clock) (*PackCaps, error) {
	if r == nil || governed == nil || clk == nil || policyCap < modes.Off || policyCap > modes.Governed {
		return nil, ErrConfig
	}
	return &PackCaps{registry: r, governed: governed, policyCap: policyCap, clock: clk}, nil
}

// Caps implements CapSource.
func (p *PackCaps) Caps(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Caps, error) {
	if p == nil || p.registry == nil || p.governed == nil || p.clock == nil {
		return modes.Caps{}, ErrConfig
	}
	caps := modes.Caps{Policy: p.policyCap}
	if p.registry.Registered(capabilityID) && !p.registry.IsProhibited(capabilityID) {
		caps.Pack = modes.Governed
	}
	connector, command, isGoverned := p.governed(capabilityID)
	if !isGoverned {
		caps.Tier = modes.Governed
		return caps, nil
	}
	var tier string
	var validUntil time.Time
	err := tx.QueryRow(ctx, `SELECT tier, valid_until FROM connector_qualification WHERE tenant_id = $1 AND connector_id = $2 AND command = $3 ORDER BY qualified_at DESC LIMIT 1`,
		tenantID, connector, command).Scan(&tier, &validUntil)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		caps.Tier = modes.TierCap("", false)
	case err != nil:
		return modes.Caps{}, fmt.Errorf("modegate: the connector qualification could not be read: %w", err)
	default:
		caps.Tier = modes.TierCap(tier, p.clock.Now().Before(validUntil))
	}
	return caps, nil
}
