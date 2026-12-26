package bridge

// wholeList says that a list may prove an absence or an "exactly one" (INV-19): the target says it is whole and names no next page. The two together contradict each other and prove nothing.
func wholeList(complete bool, next string) bool { return complete && next == "" }
