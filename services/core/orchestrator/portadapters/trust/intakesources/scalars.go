package intakesources

import (
	"context"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// Scalar variables (A1391, A1392; REQ-TRU-004, REQ-TRU-005; INV-16, INV-19, INV-14). A rule may read one field of the one sealed row of an evidence entity as the variable `<entity>.<field>`: the
// row is the one the evidence mapping reads from the entity's item of the sealed snapshot, exactly as the Reconciler read it. The reader serves only the entities it was given; a dotted
// variable of any other entity stays refused by name. The item must be there exactly once, KNOWN, and its payload exactly the sealed one (an error and no answer otherwise, never a null).
// A field the row does not give, or gives as a value the mapping does not list, is a null that was read: a rule that compares it to a value finds them different.

// scalarOf splits `<entity>.<field>` when the entity is one the reader serves as a scalar; anything else is not a scalar variable.
func (f *Facts) scalarOf(name string) (entity, field string, ok bool) {
	if f.lists == nil {
		return "", "", false
	}
	entity, field, found := strings.Cut(name, ".")
	if !found || entity == "" || field == "" || strings.Contains(field, ".") {
		return "", "", false
	}
	if _, served := f.lists.Scalars[entity]; !served {
		return "", "", false
	}
	return entity, field, true
}

// scalars reads each scalar variable asked from the sealed snapshot of the query, as the tenant. The snapshot's items are read once.
func (f *Facts) scalars(ctx context.Context, q intake.PolicyQuery, asked map[string][2]string) (map[string]predicate.Value, error) {
	items, err := f.lists.Items.Items(ctx, q.TenantID, q.SnapshotID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]predicate.Value, len(asked))
	for name, ef := range asked {
		v, err := f.lists.scalar(ctx, q.TenantID, items, ef[0], ef[1])
		if err != nil {
			return nil, err
		}
		out[name] = v
	}
	return out, nil
}

// scalar reads one field of the one sealed row of an entity.
func (l EvidenceLists) scalar(ctx context.Context, tenantID string, items []SnapshotItem, entity, field string) (predicate.Value, error) {
	spec := l.Scalars[entity]
	payload, err := l.payloadOf(ctx, tenantID, items, entity, spec)
	if err != nil {
		return predicate.Value{}, err
	}
	rows, err := l.Rows.Rows(spec.Source, payload)
	if err != nil {
		return predicate.Value{}, wrapped(ErrList, err)
	}
	var found int
	var v predicate.Value
	for _, r := range rows {
		if r.Entity != entity {
			continue
		}
		found++
		v = r.Fields[field] // an absent field is the zero Value: a null that was read
	}
	if found != 1 {
		return predicate.Value{}, fmt.Errorf("%w: the item of %s gives %d rows, not one", ErrList, entity, found)
	}
	return v, nil
}
