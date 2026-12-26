package verify

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// RecordEvidence is the production CorrectionEvidence (REC-07).
type RecordEvidence struct {
	DB chain.Queryer
}

// Holds is not built yet.
func (e RecordEvidence) Holds(ctx context.Context, tenantID string, fc anchor.FoundCorrection) (bool, error) {
	_ = errors.New
	return false, nil
}
