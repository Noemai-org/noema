package reconcile

import (
	"fmt"
	"slices"
	"sort"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
)

// A pending value that may still end by itself (REQ-RES-005, A31). A pack may say, on a pending marker, for how many seconds after its effective time a fact with that value is worth waiting for. When no rule
// speaks, nothing disagrees and every required source answered, the result waits until then, through the same Wait as a disagreement inside its window: no verdict, no write (INV-20). The value of an item
// that is not KNOWN is no fact (A160): it can only make the answer wait, never decide it.

// WaitsOn reports whether a pending value of the entity may make an answer wait: only then is what a source showed on an UNKNOWN item needed.
func (rs *RuleSet) WaitsOn(entity string) bool {
	return slices.ContainsFunc(rs.pending, func(p pendingMarker) bool { return p.Entity == entity && p.WaitSeconds > 0 })
}

// checkPending refuses a marker that can never mean what it says: seconds below 0, no value, a name the rule set does not declare, or one value marked twice (which of the two would count?).
func (rs *RuleSet) checkPending() error {
	seen := map[factRef]bool{}
	for _, p := range rs.pending {
		if p.WaitSeconds < 0 || len(p.Values) == 0 {
			return fmt.Errorf("%w: the pending marker of %s.%s has no value or a negative wait", errRuleSet, p.Entity, p.Field)
		}
		for _, v := range p.Values {
			ref := factRef{Entity: p.Entity, Field: p.Field, Value: v}
			if err := rs.checkRef(ref); err != nil {
				return err
			}
			if seen[ref] {
				return fmt.Errorf("%w: %s.%s marks %q as pending twice", errRuleSet, p.Entity, p.Field, v)
			}
			seen[ref] = true
		}
	}
	return nil
}

// pendingWait is the wait the marked pending values of the items allow, with the ids of those items; nil when there is none, when a required item is unavailable, or when one of them has no time or is
// past it: one value that is not worth waiting for ends the wait of the others, as an expired pair does (the pack then routes the answer as if nothing waited).
func (rs *RuleSet) pendingWait(items []Evidence, now int64) (*Wait, []string) {
	var wait *Wait
	var ids []string
	labels := map[string]bool{}
	for _, it := range items {
		if it.Status == Unavailable && it.Required {
			return nil, nil
		}
		for _, p := range rs.pending {
			if p.Entity != it.Entity || !p.marks(it) {
				continue
			}
			until := it.EffectiveAt + p.WaitSeconds
			if it.EffectiveAt > now || until <= now { // no seconds end at the effective time, which is past; a sum past the end of time is negative, so it is no time either
				return nil, nil
			}
			if wait == nil {
				wait = &Wait{Until: until}
			}
			wait.Until = min(wait.Until, until)
			labels["pending:"+it.Entity], ids = true, append(ids, it.ID)
		}
	}
	if wait == nil {
		return nil, nil
	}
	for l := range labels {
		wait.Labels = append(wait.Labels, l)
	}
	sort.Strings(wait.Labels)
	return wait, slices.Compact(ids)
}

// marks reports whether the item has the marker's value: as a fact when it is KNOWN, as what its source showed when it is UNKNOWN. Any other status shows nothing that can be waited for.
func (p pendingMarker) marks(it Evidence) bool {
	var from map[string]predicate.Value
	switch it.Status {
	case Known:
		from = it.Fields
	case Unknown:
		from = it.Shown
	}
	v, ok := from[p.Field]
	return ok && slices.Contains(p.Values, v.S)
}
