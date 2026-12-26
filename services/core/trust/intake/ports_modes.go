package intake

import "context"

// ReasonModeNotSet is the core reason code of a write whose capability has no mode setting (A2285; REQ-TRU-017: "A capability is inactive until the customer explicitly enables it"). It is one word of the closed
// list of the contract (enums.v5 CoreReasonCode). It is not MODE_NOT_ENABLED, which is about the deployment mode of a proposal (REQ-TRU-011).
const ReasonModeNotSet = "CAPABILITY_MODE_NOT_SET"

// ModeSettings says whether the enterprise has ever set the mode of a capability for the tenant. It answers that one question and no other: what a set mode allows is the Recorder's mode gate, which reads the
// setting again in the transaction that issues the grant (INV-03, INV-17). A setting that cannot be read is an error, never "not set" and never "set".
type ModeSettings interface {
	HasMode(ctx context.Context, tenantID, capabilityID string) (bool, error)
}
