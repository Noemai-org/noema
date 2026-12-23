package reconcile

// FreezeBasis is what a freeze row is built from (RES-02, RES-04; REQ-RES-002, A794): the rule set that classified the sealed evidence and its whole result, which names the rule and the evidence. A
// reconciliation carries one only when its classification freezes the target, so a caller cannot build a row from anything else.
type FreezeBasis struct {
	RulesetID string
	Result    Result
}

// NewFreezeBasis returns the basis of a result that freezes its target, and nil for every other result.
func NewFreezeBasis(rulesetID string, res Result) *FreezeBasis {
	return nil // stub: written by the next commit
}

// Freezes reports that the classification freezes its target: a contradiction (INV-20) or a confirmed compensation (A789, A794).
func (c Classification) Freezes() bool {
	return false // stub: written by the next commit
}

// Freeze builds the freeze row of the target in the investigation, with the cause the classification gives (A794). Any other classification is ErrNotContradictory.
func (b *FreezeBasis) Freeze(tenantID, correlationID, target string) (FreezeSet, error) {
	return FreezeSet{}, ErrFreezeFacts // stub: written by the next commit
}
