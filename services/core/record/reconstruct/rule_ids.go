package reconstruct

// ruleIDsFact is the list of the rules of one policy version that a decision applied (REC-14, A1752; REQ-AUD-001): pack IDs, in the order of the event. An event that names no rule has no such
// member and shows none; an empty list, which no POLICY_EVALUATED has (a version of which no rule matched is a POLICY_NO_RULE_MATCHED, A2303), and an item that is not a rule ID are refused, never served.
func ruleIDsFact(key string, v any) (any, error) {
	list, err := listFact(key, v)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, projErr("%s is an empty list", key)
	}
	for i, id := range list {
		if !packIDRe.MatchString(id) {
			return nil, projErr("%s holds an item that is not a rule ID", key)
		}
		list[i] = mask(id) // masked like any other string (A331)
	}
	return list, nil
}
