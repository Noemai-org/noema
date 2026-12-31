package confirm

// The reasons a Decision Record's CONFIRMATION_REFUSED event can give (REQ-TRU-009, REQ-TRU-017; INV-25; SoT §39 approval invariant (d)). They are error codes of the contract (errors.v4
// ErrorCode), and a test compares them with it. Closed set: Trust refuses an ACCEPT for one of exactly these two causes.
const (
	// RefusalBindingMismatch: what the ACCEPT was given for no longer matches the decision (A897).
	RefusalBindingMismatch = "CONFIRMATION_BINDING_MISMATCH"
	// RefusalApproverNotEligible: after the approval and before the grant, the approver's or the initiating principal's authority was not shown to be in force (TRU-23).
	RefusalApproverNotEligible = "APPROVER_NOT_ELIGIBLE"
)

// RefusalReasonKnown is true for the two reasons above, compared exactly. The empty string is not a reason: a writer that names none uses RefusalBindingMismatch (A897).
func RefusalReasonKnown(reason string) bool {
	return reason == RefusalBindingMismatch || reason == RefusalApproverNotEligible
}
