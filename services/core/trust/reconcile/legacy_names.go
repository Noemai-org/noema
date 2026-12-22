package reconcile

import "github.com/Noemai-org/noema/services/core/internal/contracts"

// legacyClassificationNames is the one table of the old classification names (A1067, ruling D1 of the neutrality register; AGENT-15). Four names of the closed twelve were renamed in
// enums.v3 (PERD §22.3); the other eight and the terminal rules (REQ-STM-002) are unchanged. The old names stay as data: a pack's rule set, trust limits, explanation templates and advice,
// and every sealed snapshot and Record event already stored carry them, and a merged contract (context-snapshot.v1 names enums.v1) lists only them. So the core reads each old name as its new
// name here and nowhere else, and writes an old name only where the contract it writes under lists no other (StoredName). Remove an entry only when no merged contract, pack or stored value
// carries it.
var legacyClassificationNames = map[string]Classification{
	string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED): OriginAppliedCounterpartUnconfirmed,
	string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING):            FinalityPending,
	string(contracts.EnumsV1TransactionClassificationREVERSALPENDING):              CompensationPending,
	"REVERSED_CONFIRMED": CompensationConfirmed,
}

// ParseClassification reads a classification name: a name of the twelve (enums.v3), or an old name of the four renamed (A1067), which is read as its new name. Anything else is not a
// classification and is refused, so the set stays closed.
func ParseClassification(s string) (Classification, bool) {
	if c, ok := legacyClassificationNames[s]; ok {
		return c, true
	}
	for _, c := range allClassifications {
		if string(c) == s {
			return c, true
		}
	}
	return "", false
}

// StoredName is the name a classification is written under where a merged contract lists only the old names: the sealed snapshot of context-snapshot.v1 (the payload of
// CONTEXT_SNAPSHOT_SEALED and the snapshot row, whose bytes are hashed) names enums.v1. The unchanged eight are written as themselves. Until a context-snapshot version that names enums.v3
// exists, this keeps every written byte as it was (A1067; AGENT-15).
func (c Classification) StoredName() string {
	for old, now := range legacyClassificationNames {
		if now == c {
			return old
		}
	}
	return string(c)
}
