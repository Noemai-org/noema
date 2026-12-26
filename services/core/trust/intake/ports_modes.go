package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// ReasonModeNotSet is the core reason code of a write whose capability has no mode setting (A2285).
const ReasonModeNotSet = decide.ReasonModeNotSet

// ModeSettings says whether the enterprise has ever set the mode of a capability for the tenant. It answers that one question and no other: what a set mode allows is the Recorder's mode gate, which reads the
// setting again in the transaction that issues the grant (INV-03, INV-17). A setting that cannot be read is an error, never "not set" and never "set".
type ModeSettings interface {
	HasMode(ctx context.Context, tenantID, capabilityID string) (bool, error)
}
