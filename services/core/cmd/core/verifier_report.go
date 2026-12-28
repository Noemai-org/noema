package main

import (
	"context"
	"log/slog"

	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// reportingVerifier logs each verdict with its fixed reason code (diagnostic only, A1405): the verdict and the reason are closed sets, so no identifier or value is logged (AGENT-13).
// It changes no answer: the result and the error are the inner verifier's, unchanged.
type reportingVerifier struct {
	inner interface {
		Verify(ctx context.Context, r outcomeverifier.Request) (outcomeverifier.Result, error)
	}
	log *slog.Logger
}

func (r reportingVerifier) Verify(ctx context.Context, req outcomeverifier.Request) (outcomeverifier.Result, error) {
	res, err := r.inner.Verify(ctx, req)
	if r.log != nil && err == nil {
		r.log.Info("verdict", "verdict", string(res.Verdict), "reason", string(res.Reason), "replayed", res.Replayed)
	}
	return res, err
}
