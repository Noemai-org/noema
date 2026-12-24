package reconcile

import "github.com/Noemai-org/noema/services/core/platform/classname"

// The one table of the old classification names is platform/classname (DEBT-72, A1544; A1067, ruling D1 of the neutrality register; AGENT-15). Four names of the closed twelve were renamed in
// enums.v3 (PERD §22.3); the other eight and the terminal rules (REQ-STM-002) are unchanged. The old names stay as data: a pack's rule set, trust limits, explanation templates and advice,
// and every snapshot sealed as context-snapshot.v1 and Record event already stored carry them. So the core reads each old name as its new name through that package, and writes only the new names
// (context-snapshot.v2, NEU-10).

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
