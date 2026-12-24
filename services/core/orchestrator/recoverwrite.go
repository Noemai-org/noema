package orchestrator

import "context"

// RecoverWrite is a stub: the red commit's.
func (w *WriteRunner) RecoverWrite(ctx context.Context, s Session, t Turn, inv Investigation, d Decision) (Result, error) {
	return w.ResumeWrite(ctx, s, t, inv, d)
}
