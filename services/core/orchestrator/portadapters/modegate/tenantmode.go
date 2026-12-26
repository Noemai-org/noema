package modegate

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// HandoffGate implements recorder.HandoffModes for the Recorder of one pack of a tenant's set (EXE-18; A2121, A2116). A named capability is the pack's own, so its gate answers. A handoff about no
// capability is open when the tenant is live, and a tenant is live through any pack of its set: a gate caps what its pack does not declare to OFF, so every pack's gate is asked.
type HandoffGate struct {
	own    *TrustGate
	set    map[string][]*TrustGate // by tenant, the gate of each pack of its set
	unread map[string]bool         // the tenants whose set holds a pack with no gate
}

// ErrPackUnread means the tenant's set holds a pack whose mode cannot be established, so a handoff about no capability is refused.
var ErrPackUnread = errors.New("modegate: a pack of the tenant's set gives no mode")

var _ recorder.HandoffModes = (*HandoffGate)(nil)

// NewHandoffGate gives the gate of a pack the gates of the packs of each tenant's set. A tenant that is not in the map has no set and is answered by the pack's own gate. unread names
// the tenants whose set holds a pack with no gate: for them only a named capability is answered.
func NewHandoffGate(own *TrustGate, set map[string][]*TrustGate, unread ...string) (*HandoffGate, error) {
	if own == nil {
		return nil, ErrConfig
	}
	for _, gates := range set {
		for _, g := range gates {
			if g == nil {
				return nil, ErrConfig
			}
		}
	}
	h := &HandoffGate{own: own, set: set, unread: make(map[string]bool, len(unread))}
	for _, tenant := range unread {
		h.unread[tenant] = true
	}
	return h, nil
}

// ModeInForce implements recorder.HandoffModes. Every gate is asked, so a setting that cannot be read is an error whatever the others say.
func (h *HandoffGate) ModeInForce(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Mode, error) {
	if h == nil || h.own == nil {
		return modes.Off, ErrConfig
	}
	if capabilityID == "" && h.unread[tenantID] {
		return modes.Off, ErrPackUnread
	}
	gates := h.set[tenantID]
	if capabilityID != "" || len(gates) == 0 {
		return h.own.ModeInForce(ctx, tx, tenantID, capabilityID)
	}
	answer := modes.Shadow
	for _, g := range gates {
		m, err := g.ModeInForce(ctx, tx, tenantID, "")
		if err != nil {
			return modes.Off, err
		}
		answer = max(answer, m)
	}
	return answer, nil
}
