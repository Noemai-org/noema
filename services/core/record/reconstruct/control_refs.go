package reconstruct

// PolicyDocument is one policy version the core holds, with the hash of its document and the control references of its rules (PCK-06, A1958).
type PolicyDocument struct {
	PolicyID, Version, DocumentHash string
	ControlRefs                     map[string][]string // rule ID to its references; a rule with none is absent
}
