package reconcile

// WaitsOn reports whether a pending value of the entity may make an answer wait.
func (rs *RuleSet) WaitsOn(string) bool { return false }
