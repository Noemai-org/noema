package rowreader

import (
	"context"

	"github.com/Noemai-org/noema/services/core/explanation"
)

var _ explanation.UnreadRefusal = (*Source)(nil)

// RefusedUnread is not built yet (OUT-04, A2157): nothing is shown, so every text keeps its claim.
func (s *Source) RefusedUnread(context.Context, explanation.Subject, string) (bool, error) {
	return false, nil
}
