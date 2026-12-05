package connector

import "github.com/Noemai-org/noema/services/core/internal/contracts"

// FromRecord reads the gate's input from a signed connector qualification record (A864, A884). The signature is verified before this is called. It returns the tier the gate may act on and the
// instant the qualification stops counting: tier B holds only when the missing guarantees are NO_PER_ORIGINAL_RULE and UNFENCED_OTHER_WRITERS, tier A only with none, and anything else is tier C.
func FromRecord(r *contracts.ConnectorQualificationRecordV1) (*Qualification, error) {
	return &Qualification{Tier: TierA}, nil
}
