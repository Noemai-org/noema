package reconstruct

// ruleIDsFact is the list of the rules of one policy version that a decision applied (REC-14, A1752; REQ-AUD-001): pack IDs, in the order of the event. An event that names no rule has no such
// member and shows none; an empty list says that the version was evaluated and no rule matched (TRU-08), and is shown as one. An item that is not a rule ID is refused, never served.
func ruleIDsFact(key string, v any) (any, error) {
	list, err := listFact(key, v)
	if err != nil {
		return nil, err
	}
	for i, id := range list {
		if !packIDRe.MatchString(id) {
			return nil, projErr("%s holds an item that is not a rule ID", key)
		}
		list[i] = mask(id) // masked like any other string (A331)
	}
	return list, nil
}
