package orchestrator

import "context"

// RecoverWrite is ResumeWrite for the recovery pass (STM-05, A1953; REQ-RCV-001, INV-03, AGENT-08), and the one port through which that pass may ask Trust again. It verifies by key what the
// Record shows as spent and asks Trust when the verdict is not ACHIEVED, from whatever state the run stopped in. Of Trust's answer it takes only a handoff or a hold; any other, a new
// ALLOW included, is ErrOutcomeUnknown with the investigation left in EVALUATING and nothing given to the Executor. It never spends a grant, an unspent one included (ErrNotResumable).
func (w *WriteRunner) RecoverWrite(ctx context.Context, s Session, t Turn, inv Investigation, d Decision) (Result, error) {
	return w.resume(ctx, s, t, inv, d, true)
}
