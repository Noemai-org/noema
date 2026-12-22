package confirm_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// TRU-23 (REQ-TRU-009, REQ-TRU-017 (d); INV-25): the reasons of a refused confirmation are the contract's error codes, exactly two, compared exactly.
func TestTheRefusalReasonsAreTheContractsErrorCodesAndNothingElseIsKnown(t *testing.T) {
	if confirm.RefusalBindingMismatch != string(contracts.ErrorsV4ErrorCodeCONFIRMATIONBINDINGMISMATCH) || confirm.RefusalApproverNotEligible != string(contracts.ErrorsV4ErrorCodeAPPROVERNOTELIGIBLE) {
		t.Fatalf("%q and %q are not the contract's codes", confirm.RefusalBindingMismatch, confirm.RefusalApproverNotEligible)
	}
	for _, ok := range []string{confirm.RefusalBindingMismatch, confirm.RefusalApproverNotEligible} {
		if !confirm.RefusalReasonKnown(ok) {
			t.Errorf("%q is not known", ok)
		}
	}
	for _, bad := range []string{"", "approver_not_eligible", " APPROVER_NOT_ELIGIBLE", "GRANT_INVALID", "NOT_AUTHORIZED", "APPROVER_NOT_ELIGIBLE\n"} {
		if confirm.RefusalReasonKnown(bad) {
			t.Errorf("%q is known", bad)
		}
	}
}
