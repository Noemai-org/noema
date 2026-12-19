package reconcile

import "github.com/Noemai-org/noema/services/core/platform/classname"

// The one table of the old classification names is platform/classname (DEBT-72, A1544; A1067, ruling D1 of the neutrality register; AGENT-15). Four names of the closed twelve were renamed in
// enums.v3 (PERD §22.3); the other eight and the terminal rules (REQ-STM-002) are unchanged. The old names stay as data: a pack's rule set, trust limits, explanation templates and advice,
// and every sealed snapshot and Record event already stored carry them, and a merged contract (context-snapshot.v1 names enums.v1) lists only them. So the core reads each old name as its new
// name through that package, and writes an old name only where the contract it writes under lists no other (StoredName).

// ParseClassification reads a classification name: a name of the twelve (enums.v3), or an old name of the four renamed (A1067), which is read as its new name. Anything else is not a
// classification and is refused, so the set stays closed.
func ParseClassification(s string) (Classification, bool) {
	current, ok := classname.Current(s)
	if !ok {
		return "", false
	}
	for _, c := range allClassifications {
		if string(c) == current {
			return c, true
		}
	}
	return "", false
}

// StoredName is the name a classification is written under where a merged contract lists only the old names: the sealed snapshot of context-snapshot.v1 (the payload of
// CONTEXT_SNAPSHOT_SEALED and the snapshot row, whose bytes are hashed) names enums.v1. The unchanged eight are written as themselves. Until a context-snapshot version that names enums.v3
// exists, this keeps every written byte as it was (A1067; AGENT-15).
func (c Classification) StoredName() string {
	if old, ok := classname.Old(string(c)); ok {
		return old
	}
	return string(c)
}
