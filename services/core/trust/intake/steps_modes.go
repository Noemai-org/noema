package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// modeGate is the last question of T11 for a write that would go on. RED: not built.
func (e *evaluation) modeGate(context.Context, decide.ResolvedIntent) (d decide.Decision, stop bool, err error) {
	return decide.Decision{}, false, nil
}
