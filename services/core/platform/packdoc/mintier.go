package packdoc

import "github.com/Noemai-org/noema/services/core/internal/contracts"

// noMinimumTierMinor is the last minor of pack.v3 whose adapter bindings carry no minimum connector tier.
const noMinimumTierMinor = "3.1"

// checkMinimumTiers refuses a minimum connector tier on an adapter binding that would mean two things or nothing (EXE-16; A1071, A1890; REQ-EXE-010; INV-34): in a pack of an earlier minor, beside a
// governed write (which declares its own), on a delivery (a handoff is not governed by tiers), or on a capability with a financial or access consequence, which has to be a governed write.
// A consequence the pack leaves out is a refusal, never a NONE.
func checkMinimumTiers(pack contracts.PackV3) error {
	kinds := boundArchetypes(pack)
	for _, c := range pack.Capabilities {
		if c.AdapterBinding == nil || c.AdapterBinding.MinConnectorTier == nil {
			continue
		}
		id, p := string(c.CapabilityId), c.ConsequenceProfile
		switch {
		case pack.SchemaVersion == noHandoffMinor || pack.SchemaVersion == noMinimumTierMinor:
			return refusal{"min_connector_tier: a minimum on an adapter binding belongs to minor 3.2"}
		case c.GovernedWrite != nil:
			return refusal{"min_connector_tier: " + id + " is a governed write and declares its minimum there"}
		case kinds[c.CapabilityId] == deliverHandoff:
			return refusal{"min_connector_tier: " + id + " is bound to DELIVER_HANDOFF, which is not governed by tiers"}
		case p == nil || p.Financial != contracts.EnumsV1ConsequenceLevelNONE || p.Access != contracts.EnumsV1ConsequenceLevelNONE:
			return refusal{"min_connector_tier: " + id + " has a financial or access consequence other than NONE and is no governed write"}
		}
	}
	return nil
}
