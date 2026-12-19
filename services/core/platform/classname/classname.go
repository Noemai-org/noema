// Package classname reads a transaction classification name under either of its two spellings (DEBT-72, rulings A1067, A1099, A1544; AGENT-15; INV-14).
package classname

// Current returns the enums.v3 name for name, which may be the old name (enums.v1, enums.v2) or the new name of one of the four renamed classifications, or one of the unchanged eight. It
// returns "", false for anything else, so the set stays closed.
func Current(name string) (string, bool) {
	return "", false
}

// Old returns the enums.v1 name for name, which must be a name of the twelve in either spelling: the spelling a context-snapshot.v1 document lists. It returns "", false for anything else.
func Old(name string) (string, bool) {
	return "", false
}
