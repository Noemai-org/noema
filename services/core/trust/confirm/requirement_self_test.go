package confirm_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// TRU-07, TRU-15 (REQ-TRU-017; the review of noema#1610, EL): the SELF requirement has one name in code, exported by trust/confirm, and it is the contract's own value. Other packages use it, not the literal.
func TestTheSelfRequirementHasOneNameAndItIsTheContractsValue(t *testing.T) {
	if confirm.RequirementSelf != string(contracts.EnumsV1ApproverRequirementOption1SELF) {
		t.Fatalf("%q is not the contract's SELF %q", confirm.RequirementSelf, contracts.EnumsV1ApproverRequirementOption1SELF)
	}
}
