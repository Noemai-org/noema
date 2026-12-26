package anchorcorrect

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// RecordWriter is the Recorder: it appends SECURITY_EVENT ANCHOR_CORRECTED (REC-07).
type RecordWriter struct {
	Logins        controlplane.Logins
	Appender      *chain.Appender
	CorrelationID func() (string, error)
	Timeout       time.Duration
}

// RecordCorrection is not built yet.
func (w RecordWriter) RecordCorrection(ctx context.Context, actor Actor, c anchor.Correction) error {
	return errors.New("anchorcorrect: not built")
}
