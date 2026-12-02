package replay

import (
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// NewCandidatePolicies builds the policy source of a candidate from the bytes of a pack. The candidate is the only version of its policy, published at time 1
// in memory: nothing is written to the publication store, and no other version applies.
func NewCandidatePolicies(pack []byte, adm intakeadapters.Admissions, facts intakeadapters.FactSource) (intake.Policies, error) {
	return nil, errNotBuilt
}
