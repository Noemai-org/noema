package reconciler

import (
	"context"
	"errors"
	"slices"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/payloadread"
	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

// shown is what the source of an UNKNOWN item showed, by entity: the mapped values of its sealed payload, and only when the item feeds an entity whose pending value may make the answer wait (REQ-RES-005). A
// source that says a thing is not final is UNKNOWN and gives no fact (A160), but what it said is why the answer may wait. The values go to a member no rule reads, and never to Facts. A payload that is not
// the sealed one shows nothing; a store that fails is an error, as for a KNOWN item.
func (r *Reconciler) shown(ctx context.Context, tenantID string, it layer.Item, g itemRows) (map[string]map[string]predicate.Value, error) {
	waits := func(row mapping.Row) bool { return r.c.RuleSet.WaitsOn(row.Entity) }
	if g.status != reconcile.Unknown || !slices.ContainsFunc(g.mapped, waits) {
		return nil, nil
	}
	payload, err := r.c.Payloads.Payload(ctx, tenantID, it)
	switch {
	case err == nil:
	case errors.Is(err, payloadread.ErrHashMismatch), errors.Is(err, payloadread.ErrNotObject), errors.Is(err, payloadread.ErrNotCanonical):
		return nil, nil
	default:
		return nil, &opError{kind: readRefusal{readWhy(err)}, cause: err}
	}
	rows, err := r.c.Mapping.Rows(it.Source, payload)
	if err != nil {
		return nil, itemRefusal{"source unknown to the mapping"}
	}
	out := map[string]map[string]predicate.Value{}
	for _, row := range rows {
		out[row.Entity] = row.Fields // every entity of the source: a marked value with no seconds ends the wait of the others, as it does on a KNOWN item
	}
	return out, nil
}
