package confirm

// The initiators of a request (REQ-TRU-017, REQ-TRU-009; SoT §39 and §43.2a approval invariant (a); INV-25, AGENT-22).
//
// No initiator of any actor kind (a person, an agent or a system principal) approves their own action: the approver must differ from the principal that initiated it. The kind does not
// matter here, only the identity: a principal's own ID is the requester's, and a delegation chain may put the same person behind two principals (an agent and the person it acts for). Every
// principal in that chain counts as an initiator. SELF is the one requirement that is the requester's own answer: it confirms the requesting person's own intent and is not an approval.

// isInitiator is true when id is the requester or any principal that stands behind the requester in the delegation chain. An empty id is never an initiator (it is never an approver either:
// eligible refuses it before this is asked).
func isInitiator(req Request, id string) bool {
	if id == "" {
		return false
	}
	if id == req.RequesterID {
		return true
	}
	for _, other := range req.AlsoInitiatedBy {
		if other == id {
			return true
		}
	}
	return false
}

// mayApprove is the independence rule for every requirement but SELF: the requester was recorded (a request that does not say who made it cannot show that the approver is someone else)
// and the approver is not an initiator.
func mayApprove(req Request, approverID string) bool {
	return req.RequesterID != "" && !isInitiator(req, approverID)
}
