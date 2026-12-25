package layer_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
)

// REQ-CTX-002, REQ-CAP-003; INV-19 (found by CAP-01's end-to-end read test): a read that gave no fact names no event time. The one time known of it is the read's own, so the item carries that,
// in the row and in the answer: an item with no time at all is refused by everything that classifies evidence, and an UNAVAILABLE source would then be an error and not UNAVAILABLE evidence.
// A KNOWN item with no event time is left as it is, and stays refused there: a fact is never given a time its source did not give.
func TestAnItemThatIsNoFactCarriesTheTimeOfTheReadWhenNoEventTimeIsKnown(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	given := readAt.Add(-time.Minute)
	for name, c := range map[string]struct {
		class       layer.ReadClass
		determinate bool
		effective   time.Time
		want        time.Time
	}{
		"an open circuit":                       {layer.ReadCircuitOpen, false, time.Time{}, readAt},
		"a source that is down":                 {layer.ReadServerError, false, time.Time{}, readAt},
		"a timeout":                             {layer.ReadTimeout, false, time.Time{}, readAt},
		"an answer that settles nothing":        {layer.ReadOK, false, time.Time{}, readAt},
		"an indeterminate answer with its time": {layer.ReadOK, false, given, given},
		"a fact with no time":                   {layer.ReadOK, true, time.Time{}, time.Time{}},
	} {
		o := observation(tenantA, c.class)
		o.EffectiveAt, o.Read.Determinate = c.effective, c.determinate
		if c.class != layer.ReadOK {
			o.Payload, o.RawHash, o.NoBytes = nil, "", true
		}
		item, err := b.Record(ctx(t), o)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !item.EffectiveAt.Equal(c.want) {
			t.Errorf("%s: a %s item is effective at %v; want %v", name, item.Status, item.EffectiveAt, c.want)
		}
		var stored time.Time
		if err := w.admin.QueryRow(ctx(t), `SELECT effective_at FROM evidence_item WHERE evidence_id = $1`, item.EvidenceID).Scan(&stored); err != nil || !stored.Equal(item.EffectiveAt) {
			t.Errorf("%s: the row holds %v, %v; want what the item says", name, stored, err)
		}
	}
}
