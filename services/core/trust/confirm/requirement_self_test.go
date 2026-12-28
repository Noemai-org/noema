package confirm_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// REQ-TRU-009, INV-25: the route that decides whether an ACCEPT needs an approver token reads the requirement name from confirm, not from a string literal of its own, so a rename cannot re-open the path.
func TestTheSelfRequirementNameIsOneConstant(t *testing.T) {
	if confirm.RequirementSelf != "SELF" {
		t.Fatalf("RequirementSelf = %q", confirm.RequirementSelf)
	}
}
