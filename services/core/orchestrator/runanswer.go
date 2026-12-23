package orchestrator

import "context"

// ContinueAfterAnswer is not built yet (AMB-05).
func (w *WriteRunner) ContinueAfterAnswer(context.Context, Session, Turn, Investigation, string) (Result, error) {
	return Result{}, nil
}
