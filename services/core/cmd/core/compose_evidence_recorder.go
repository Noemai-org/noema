package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// EnvEvidenceRecordTimeout bounds one append of the injection Recorder, in whole milliseconds (A754). Required once the evidence login is configured, no default.
const EnvEvidenceRecordTimeout = "NOEMA_EVIDENCE_RECORD_TIMEOUT_MS"

func buildEvidenceRecorder(ctx context.Context, env Env, clk clock.Clock, gen chain.IDSource) (interface{}, func(), error) {
	return nil, nil, nil
}
