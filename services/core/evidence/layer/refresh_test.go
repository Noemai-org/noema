package layer_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// EVD-02 slice 2 (REQ-CTX-003; INV-16, INV-23; EC-S12 to EC-S15; US-15): when a fact that had grown older than its effective limit is read again for the same evaluation subject, the Record says so.
// All data is SYNTHETIC.

const synthLimit = 300 * time.Second

func (w *world) refreshes(t *testing.T) []string {
	t.Helper()
	return w.rows(t, `SELECT payload->>'prior_evidence_id' || ' ' || (payload->>'evidence_id') || ' ' || (payload->>'limit_seconds') || ' ' || (payload->>'limit_set_by') || ' ' || (payload->>'fact_status')
		FROM record_event WHERE event_type = 'EVIDENCE_REFRESHED' AND object_ref = payload->>'evidence_id' ORDER BY tenant_id, seq`)
}

// readAfter records a second read of the same thing `later` after the first.
func readAfter(t *testing.T, b *layer.Builder, later time.Duration, change func(*layer.Observation)) layer.Item {
	t.Helper()
	o := observation(tenantA, layer.ReadOK)
	o.Read.ReadAt = readAt.Add(later)
	if change != nil {
		change(&o)
	}
	b.Clock = clock.NewManual(o.Read.ReadAt)
	item, err := b.Record(ctx(t), o)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestUS15AStaleFactThatIsReadAgainIsRecordedAsRefreshed(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	first := readAfter(t, b, 0, nil)
	second := readAfter(t, b, synthLimit+time.Second, nil)
	if got, want := w.refreshes(t), []string{first.EvidenceID + " " + second.EvidenceID + " 300 SOURCE KNOWN"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("refresh events %v, want %v", got, want)
	}
	order := w.rows(t, `SELECT event_type FROM record_event WHERE tenant_id = $1 ORDER BY seq`, tenantA)
	if want := []string{"EVIDENCE_READ", "EVIDENCE_READ", "EVIDENCE_REFRESHED"}; !reflect.DeepEqual(order, want) {
		t.Errorf("the chain is %v, want %v", order, want)
	}
}

// The boundary (EC-S12): an item exactly at its limit is fresh. The limit is the strictest one, so the profile's tightens it.
func TestTheRefreshFollowsTheEffectiveLimitAtItsBoundary(t *testing.T) {
	profile := func(o *layer.Observation) { o.Src.ProfileLimit = 60 * time.Second }
	for name, c := range map[string]struct {
		later  time.Duration
		change func(*layer.Observation)
		want   int
	}{
		"at the source's limit": {synthLimit, nil, 0}, "a microsecond past it": {synthLimit + time.Microsecond, nil, 1},
		"at the profile's limit": {60 * time.Second, profile, 0}, "past the profile's limit": {61 * time.Second, profile, 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			b, _ := newBuilder(t, w, tenantA, false)
			readAfter(t, b, 0, c.change)
			readAfter(t, b, c.later, c.change)
			if got := w.refreshes(t); len(got) != c.want {
				t.Errorf("refresh events %v, want %d", got, c.want)
			}
		})
	}
}

// What is not a refresh: another source, record, scope, reader or conversation; a read that brought no fact; and a second read after the refresh, which finds a fresh item.
func TestOnlyTheSameStaleFactReadAgainIsARefresh(t *testing.T) {
	for name, change := range map[string]func(*layer.Observation){
		"another source":       func(o *layer.Observation) { o.Source = "sim.src.switch" },
		"another record":       func(o *layer.Observation) { o.SourceRecordID = "rec-2" },
		"another scope":        func(o *layer.Observation) { o.ResourceScope = "res_other" },
		"another person":       func(o *layer.Observation) { o.PrincipalScope = "prn_other" },
		"another reader":       func(o *layer.Observation) { o.ReadBy = "OUTCOME" },
		"another conversation": func(o *layer.Observation) { o.CorrelationID = "corr_synthetic02" },
		"no answer": func(o *layer.Observation) {
			o.Read.Class, o.Payload, o.RawHash, o.NoBytes = layer.ReadTimeout, nil, "", true
		},
		"no settled answer": func(o *layer.Observation) { o.Read.Determinate = false },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			b, _ := newBuilder(t, w, tenantA, false)
			readAfter(t, b, 0, nil)
			readAfter(t, b, synthLimit+time.Second, change)
			if got := w.refreshes(t); len(got) != 0 {
				t.Errorf("refresh events %v, want none", got)
			}
		})
	}
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	readAfter(t, b, 0, nil)
	stale := readAfter(t, b, 2*synthLimit, nil)
	readAfter(t, b, 2*synthLimit+time.Second, nil)
	readAfter(t, b, 5*synthLimit, func(o *layer.Observation) {
		o.Read.Class, o.Payload, o.RawHash, o.NoBytes = layer.ReadTimeout, nil, "", true
	})
	last := readAfter(t, b, 6*synthLimit, nil) // the read between brought no fact: the older fact is what is replaced
	if got := w.refreshes(t); len(got) != 2 || stale.EvidenceID == "" || last.EvidenceID == "" {
		t.Errorf("refresh events %v, want two", got)
	}
}

// Another tenant's stale item is never seen, whatever its references are (INV-11).
func TestARefreshNeverRestsOnAnotherTenantsItem(t *testing.T) {
	w := newWorld(t)
	a, _ := newBuilder(t, w, tenantA, false)
	readAfter(t, a, 0, nil)
	b, _ := newBuilder(t, w, "ten_bb", false)
	readAfter(t, b, synthLimit+time.Second, func(o *layer.Observation) { o.TenantID = "ten_bb" })
	if got := w.refreshes(t); len(got) != 0 {
		t.Errorf("refresh events %v, want none", got)
	}
}

// The Record comes first (EC-E16): when the refresh cannot be appended, the new item is not stored either.
func TestARefreshThatCannotBeRecordedStoresNothing(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	readAfter(t, b, 0, nil)
	second, failing := newBuilder(t, w, tenantA, false)
	failing.failFrom = 2 // the read is appended, the refresh is not
	o := observation(tenantA, layer.ReadOK)
	o.Read.ReadAt = readAt.Add(synthLimit + time.Second)
	second.Clock = clock.NewManual(o.Read.ReadAt)
	if _, err := second.Record(ctx(t), o); err == nil {
		t.Fatalf("the item was stored without its refresh event: %v", err)
	}
	if n := w.count(t, `SELECT count(*) FROM evidence_item`); n != 1 {
		t.Errorf("%d items stored, want the first only", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event`); n != 1 {
		t.Errorf("%d events stored, want the first only", n)
	}
}
