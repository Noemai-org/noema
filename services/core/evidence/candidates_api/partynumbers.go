package candidates_api

// party is what the source says of the other party of one row: its name, normalised, and the last four digits of what it holds ("" when the source does not say).
type party struct{ name, suffix string }

// partyNumbers gives each party of an answer its ordinal, in the order they are met (REQ-AMB-004). Two parties of one name are two when the source states a different suffix for them (AMB-03). A row
// with no suffix cannot be told from another of its name, so it takes the number that name has first, and never one that would say it is somebody else.
type partyNumbers struct {
	next  int
	first map[string]int  // name to its first number
	held  map[string]bool // names whose first number is a stated suffix's
	told  map[party]int   // stated parties
}

func newPartyNumbers() *partyNumbers {
	return &partyNumbers{first: map[string]int{}, held: map[string]bool{}, told: map[party]int{}}
}

func (n *partyNumbers) of(p party) int {
	first, met := n.first[p.name]
	if !met {
		n.next++
		first, n.first[p.name] = n.next, n.next
	}
	if p.suffix == "" {
		return first
	}
	if got, ok := n.told[p]; ok {
		return got
	}
	if n.held[p.name] {
		n.next++
		first = n.next
	}
	n.held[p.name], n.told[p] = true, first
	return first
}
