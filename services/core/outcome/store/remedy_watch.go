package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// errNoWatcher is returned, before anything is written, by a store that is asked to open a watch and has no post-remedy writer: a verdict or a finding that asks for a watch is never stored without it
// (fail closed).
var errNoWatcher = errors.New(errPrefix + "a watch was asked for and the store has no post-remedy writer")

// openRequest is the post-remedy writer's request for the watch the composition asked for. The tenant and the correlation are those of the verdict or the finding it is stored with; every other member
// is the caller's and none has a default.
func openRequest(tenantID, correlationID string, rw *verifier.RemedyWatch) postremedy.OpenRequest {
	req := postremedy.OpenRequest{TenantID: tenantID, CorrelationID: correlationID, DecisionID: rw.DecisionID, SlotKey: rw.SlotKey, SlotEpoch: rw.SlotEpoch, GrantID: rw.GrantID,
		OpensAt: rw.OpensAt, WindowSeconds: rw.WindowSeconds}
	if f := rw.FirstRead; f != nil {
		req.FirstRead = &postremedy.FirstRead{CorrelationID: f.CorrelationID, Answer: f.Answer, Capability: f.Capability, TargetRef: f.TargetRef, AsOf: f.AsOf,
			InFlightHorizonSeconds: f.InFlightHorizonSeconds, Unit: f.Unit, Magnitude: f.Magnitude}
	}
	return req
}

// openWatch opens the watch in the caller's transaction (A1132, A1147). Any error is the caller's to roll back with: the verdict or the finding it was stored with is not kept.
func openWatch(ctx context.Context, tx pgx.Tx, watcher *postremedy.Writer, tenantID, correlationID string, rw *verifier.RemedyWatch) error {
	if _, err := watcher.OpenIn(ctx, tx, openRequest(tenantID, correlationID, rw)); err != nil {
		return fmt.Errorf("%sopen the remedy's watch: %w", errPrefix, err)
	}
	return nil
}

// wantsWatch reports whether a verdict is stored with a watch: only an ACHIEVED verdict that asked for one. The store decides this itself and never reads it off the Write alone, so that a verifier
// that hands it a watch with another verdict still opens none.
func wantsWatch(w verifier.Write) bool {
	return w.Verdict.Verdict == verifier.Achieved && w.RemedyWatch != nil
}
