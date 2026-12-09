package recovery

import (
	"context"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// RecordRows reads the verified rows of one tenant's chain.
type RecordRows interface {
	Rows(ctx context.Context, tenantID string) ([]chain.Row, error)
}

// RecordFindings is not built yet.
type RecordFindings struct{ Rows RecordRows }

var _ Findings = RecordFindings{}

// Latest is not built yet.
func (RecordFindings) Latest(context.Context, Request) (Finding, error) { return Finding{}, nil }
