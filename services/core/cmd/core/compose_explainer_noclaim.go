package main

import (
	"context"
	"log/slog"

	"github.com/Noemai-org/noema/services/core/explanation"
)

var _ explanation.UnreadRefusal = routedFacts(nil)

// RefusedUnread asks the configured pack's source, as ExplainsReject does: the answer is about the stored decision and is the same whichever pack words it (OUT-04, A2157).
func (r routedFacts) RefusedUnread(ctx context.Context, s explanation.Subject, decisionID string) (bool, error) {
	if len(r) == 0 {
		return false, nil
	}
	asker, ok := r[0].(explanation.UnreadRefusal)
	if !ok {
		return false, nil
	}
	return asker.RefusedUnread(ctx, s, decisionID)
}

// logKeptClaim leaves the fixed code of a text that kept its claim because the rows could not be read: the person got the same words, and the Record shows a statement that no fact stands behind.
func logKeptClaim(ex explanation.Explanation) {
	if ex.KeptClaim != "" {
		slog.Warn("explanation recorded with its claim", "reason", ex.KeptClaim)
	}
}
