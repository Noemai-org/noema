package portread

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// TransactionReader reads one subject through the generic port (EVD-07 slice 2; A1766, A1800) and records the evidence. Every field is required, except Versions and Sources.Finality.
type TransactionReader struct {
	Source      sourceread.Reader
	Sources     Sources
	Rec         Recorder
	Clock       clock.Clock
	ReadBy      string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout time.Duration // the deadline of each read; from configuration, zero refuses every read (AGENT-16)
	// DataSource and Synthetic label a read that failed and so has no provenance; a successful read carries the connector's own label.
	DataSource  string
	Synthetic   bool
	SubjectKind string              // the kind the version read names the subject by; empty: the primary source's
	Versions    sourceread.Versions // the target's own version token (A1425); nil leaves the payload as the connector gave it
}

// ReadTransaction is not built yet.
func (r *TransactionReader) ReadTransaction(context.Context, sourceread.Scope, string, string) ([]layer.Item, error) {
	return nil, errors.New(prefix + "not built")
}
