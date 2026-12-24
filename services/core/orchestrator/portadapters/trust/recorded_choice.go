package trustport

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

var _ intake.RecordedChoices = (*ClarifyHistory)(nil)

func (h *ClarifyHistory) Chose(context.Context, string, string, string, string, int, string) (bool, error) {
	return false, nil
}
