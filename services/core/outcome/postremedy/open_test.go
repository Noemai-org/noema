package postremedy_test

// OUT-06 slice 3 (A1113, A1115; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12; EC-E16, PERD 32.4): OpenWatch writes POST_REMEDY_WATCH_OPENED, as core-outcome with the payload of
// record-event.v4 minor 4.4, and binds the table row to it in the same transaction.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func decodeStrict(t testing.TB, payload string, into any) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		t.Fatalf("the stored payload %s is not the contract's: %v", payload, err)
	}
}

// REQ-VER-007, REQ-AUD-001, INV-37: one event, as core-outcome, schema_version 4.4 in the column and in the signed body, whose payload is exactly the contract's PostRemedyWatchOpenedPayload; the row is OPEN,
// bound to that event; both are written by one transaction (the same xmin); the instant of the event is the injected clock's; the chain verifies.
func TestOpenWatchWritesTheOpenedEventAndTheRowInOneTransaction(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	res, err := w.writerA().OpenWatch(ctx(t), r.openRequest())
	if err != nil || res.Replayed || res.WatchID == "" || res.EventID == "" {
		t.Fatalf("open: %+v %v", res, err)
	}
	evs := w.events(t, tenantA, allThree...)
	if len(evs) != 1 {
		t.Fatalf("%d events, want one POST_REMEDY_WATCH_OPENED", len(evs))
	}
	e := evs[0]
	if e.Type != "POST_REMEDY_WATCH_OPENED" || e.WrittenBy != "core-outcome" || e.Actor != "core-outcome" || e.Column != "4.4" || e.Signed != "4.4" || e.ObjectRef != res.WatchID || e.Correlation != corr || e.ID != res.EventID {
		t.Errorf("event %+v, want POST_REMEDY_WATCH_OPENED by core-outcome, 4.4 in the column and in the signed body, object_ref %s, correlation %s, id %s", e, res.WatchID, corr, res.EventID)
	}
	if !e.At.Equal(base) {
		t.Errorf("the event's instant is %v, want the injected clock's %v", e.At, base)
	}
	var p contracts.RecordEventV4PostRemedyWatchOpenedPayload
	decodeStrict(t, e.Payload, &p)
	want := contracts.RecordEventV4PostRemedyWatchOpenedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(res.WatchID), DecisionId: contracts.CommonV1DecisionId(r.dec),
		SlotKey: contracts.CommonV2SlotKey(r.slot), GrantId: contracts.CommonV1GrantId(r.grant2), OpensAt: "2026-12-10T09:00:00.000Z", ClosesAt: "2026-12-10T10:00:00.000Z"}
	if p != want {
		t.Errorf("payload %+v, want %+v", p, want)
	}
	if !strings.HasPrefix(res.WatchID, "prw_") || !res.OpensAt.Equal(base) || !res.ClosesAt.Equal(base.Add(time.Hour)) {
		t.Errorf("result %+v, want a prw_ id and the window %v to %v", res, base, base.Add(time.Hour))
	}
	row := w.watchRow(t, res.WatchID)
	if row.State != "OPEN" || row.Result != "" || row.OpenedEvent != e.ID || row.Epoch != 2 || !row.Opens.Equal(base) || !row.Closes.Equal(base.Add(time.Hour)) {
		t.Errorf("row %+v, want an OPEN watch of epoch 2 bound to %s for the window", row, e.ID)
	}
	if row.Xmin != e.Xmin {
		t.Errorf("the row was written by transaction %s and its event by %s: they must be one transaction (EC-E16)", row.Xmin, e.Xmin)
	}
	w.verifies(t, tenantA)
}

// AGENT-16: the window is pack data and has no default here. Missing, zero and negative are each a typed fault, and nothing is read or written; the same request with a window opens the watch.
func TestOpenWatchHasNoDefaultWindow(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	for name, win := range map[string]*int64{"missing": nil, "zero": i64(0), "negative": i64(-1)} {
		req := r.openRequest()
		req.WindowMS = win
		if res, err := w.writerA().OpenWatch(ctx(t), req); !errors.Is(err, postremedy.ErrNoWindow) || res != (postremedy.OpenResult{}) {
			t.Errorf("%s window: %+v %v, want ErrNoWindow and an empty result", name, res, err)
		}
	}
	huge := r.openRequest()
	huge.WindowMS = i64(1 << 62)
	if _, err := w.writerA().OpenWatch(ctx(t), huge); !errors.Is(err, postremedy.ErrRequest) {
		t.Errorf("a window no Duration holds: %v, want ErrRequest", err)
	}
	w.held(t, 0, 0, 0)
	if _, err := w.writerA().OpenWatch(ctx(t), r.openRequest()); err != nil {
		t.Fatalf("control: the same request with its window must open: %v", err)
	}
	w.held(t, 1, 1, 0)
}

// REQ-SEC-004: a request that is not well formed, and a call with no deadline or a writer that is not wired, write nothing.
func TestOpenWatchRefusesARequestThatIsNotWellFormed(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	good := r.openRequest()
	for name, mutate := range map[string]func(*postremedy.OpenRequest){
		"a tenant":         func(q *postremedy.OpenRequest) { q.TenantID = "tenant" },
		"a correlation":    func(q *postremedy.OpenRequest) { q.CorrelationID = "corr" },
		"a decision":       func(q *postremedy.OpenRequest) { q.DecisionID = "dec_" },
		"a slot key":       func(q *postremedy.OpenRequest) { q.SlotKey = "" },
		"a slot key shape": func(q *postremedy.OpenRequest) { q.SlotKey = "a b" },
		"an epoch of zero": func(q *postremedy.OpenRequest) { q.SlotEpoch = 0 },
		"an epoch too big": func(q *postremedy.OpenRequest) { q.SlotEpoch = 1 << 40 },
		"a grant":          func(q *postremedy.OpenRequest) { q.GrantID = "grant" },
	} {
		q := good
		mutate(&q)
		if res, err := w.writerA().OpenWatch(ctx(t), q); !errors.Is(err, postremedy.ErrRequest) || res != (postremedy.OpenResult{}) {
			t.Errorf("%s: %+v %v, want ErrRequest and an empty result", name, res, err)
		}
	}
	if _, err := w.writerA().OpenWatch(context.Background(), good); !errors.Is(err, postremedy.ErrConfig) {
		t.Errorf("no deadline: %v, want ErrConfig", err)
	}
	for name, wr := range map[string]*postremedy.Writer{
		"no pool":     {Reader: w.readA, Rec: w.writerA().Rec, Clock: w.clk, IDs: w.gen, RollbackTimeout: time.Second},
		"no reader":   {Pool: w.outA, Rec: w.writerA().Rec, Clock: w.clk, IDs: w.gen, RollbackTimeout: time.Second},
		"no appender": {Pool: w.outA, Reader: w.readA, Clock: w.clk, IDs: w.gen, RollbackTimeout: time.Second},
		"no clock":    {Pool: w.outA, Reader: w.readA, Rec: w.writerA().Rec, IDs: w.gen, RollbackTimeout: time.Second},
		"no ids":      {Pool: w.outA, Reader: w.readA, Rec: w.writerA().Rec, Clock: w.clk, RollbackTimeout: time.Second},
		"no rollback": {Pool: w.outA, Reader: w.readA, Rec: w.writerA().Rec, Clock: w.clk, IDs: w.gen},
	} {
		if _, err := wr.OpenWatch(ctx(t), good); !errors.Is(err, postremedy.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
	w.held(t, 0, 0, 0)
}

// The instant of a watch is taken to the millisecond, as the Record's own instants are: the payload, the row and the window agree, and a close is never allowed early by a rounding.
func TestOpenWatchTakesItsInstantsToTheMillisecond(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	w.clk.Advance(123*time.Millisecond + 456*time.Microsecond) // the watch opens at the instant of its opening event: the writer's clock, to the millisecond (A1182)
	res, err := w.writerA().OpenWatch(ctx(t), r.openRequest())
	if err != nil {
		t.Fatal(err)
	}
	want := base.Add(123 * time.Millisecond)
	row := w.watchRow(t, res.WatchID)
	if !res.OpensAt.Equal(want) || !row.Opens.Equal(want) || !row.Closes.Equal(want.Add(time.Hour)) || !res.ClosesAt.Equal(want.Add(time.Hour)) {
		t.Errorf("result %+v row %+v, want opens %v and closes %v", res, row, want, want.Add(time.Hour))
	}
	var p contracts.RecordEventV4PostRemedyWatchOpenedPayload
	decodeStrict(t, w.events(t, tenantA, allThree...)[0].Payload, &p)
	if p.OpensAt != "2026-12-10T09:00:00.123Z" || p.ClosesAt != "2026-12-10T10:00:00.123Z" {
		t.Errorf("payload window %s to %s", p.OpensAt, p.ClosesAt)
	}
}

// INV-37 (replay), AGENT-08: a replay of the same watch writes nothing twice and returns the first one. A watch of the same decision with other members is a conflict, not a replay, and writes nothing.
func TestOpenWatchReplayWritesNothingTwice(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	first := w.open(t, r)
	w.clk.Advance(time.Minute)
	second, err := w.writerA().OpenWatch(ctx(t), r.openRequest())
	if err != nil || !second.Replayed || second.WatchID != first.WatchID || second.EventID != first.EventID || !second.ClosesAt.Equal(first.ClosesAt) {
		t.Fatalf("replay: %+v %v, want the first watch %+v, replayed", second, err, first)
	}
	w.held(t, 1, 1, 0)
	other := r.openRequest()
	other.WindowMS = i64(windowSecs*1000 + 1)
	if res, err := w.writerA().OpenWatch(ctx(t), other); !errors.Is(err, postremedy.ErrConflict) || res != (postremedy.OpenResult{}) {
		t.Errorf("a watch of the same decision with another window: %+v %v, want ErrConflict", res, err)
	}
	for name, mutate := range map[string]func(*postremedy.OpenRequest){
		"another grant":    func(q *postremedy.OpenRequest) { q.GrantID = "grt_other1" },
		"another slot key": func(q *postremedy.OpenRequest) { q.SlotKey = "ex.record|rec_other" },
		"another epoch":    func(q *postremedy.OpenRequest) { q.SlotEpoch = 3 },
	} {
		q := r.openRequest()
		mutate(&q)
		if res, err := w.writerA().OpenWatch(ctx(t), q); !errors.Is(err, postremedy.ErrConflict) || res != (postremedy.OpenResult{}) {
			t.Errorf("a watch of the same decision with %s: %+v %v, want ErrConflict", name, res, err)
		}
	}
	w.held(t, 1, 1, 0)
	w.verifies(t, tenantA)
}

// Concurrent deliveries of one open: one writes, the others are replays of it; the database's own uniqueness is what decides, and a loser leaves nothing behind.
func TestConcurrentOpensWriteOneWatch(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	const n = 4
	results := make([]postremedy.OpenResult, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = w.writerA().OpenWatch(ctx(t), r.openRequest())
		}(i)
	}
	wg.Wait()
	fresh := 0
	for i := range results {
		if errs[i] != nil {
			t.Fatalf("delivery %d: %v", i, errs[i])
		}
		if !results[i].Replayed {
			fresh++
		}
		if results[i].WatchID != results[0].WatchID || results[i].EventID != results[0].EventID {
			t.Errorf("delivery %d returned %+v, want the one watch %+v", i, results[i], results[0])
		}
	}
	if fresh != 1 {
		t.Errorf("%d deliveries wrote the watch, want one", fresh)
	}
	w.held(t, 1, 1, 0)
	w.verifies(t, tenantA)
}

// INV-37, AGENT-08, REQ-SEC-004: the database decides what a watch is of. A slot that is not the remedy's (another decision, another grant, another key, another epoch), or one that was never dispatched,
// refuses the watch, and the refusal takes the event with it: the Record comes first, but a transaction that fails leaves no event.
func TestOpenWatchOfASlotThatIsNotTheRemedysWritesNothing(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	r2 := w.remedy(t, 2)
	good := r.openRequest()
	for name, mutate := range map[string]func(*postremedy.OpenRequest){
		"another decision":   func(q *postremedy.OpenRequest) { q.DecisionID = r2.dec },
		"another grant":      func(q *postremedy.OpenRequest) { q.GrantID = r2.grant2 },
		"the release grant":  func(q *postremedy.OpenRequest) { q.GrantID = r.grant },
		"another slot":       func(q *postremedy.OpenRequest) { q.SlotKey = "ex.record|rec_missing" },
		"the released epoch": func(q *postremedy.OpenRequest) { q.SlotEpoch = 1 },
		"an epoch not there": func(q *postremedy.OpenRequest) { q.SlotEpoch = 3 },
		"a decision of none": func(q *postremedy.OpenRequest) { q.DecisionID = "dec_nobody" },
	} {
		q := good
		mutate(&q)
		if res, err := w.writerA().OpenWatch(ctx(t), q); !errors.Is(err, postremedy.ErrRefused) || res != (postremedy.OpenResult{}) {
			t.Errorf("%s: %+v %v, want ErrRefused and an empty result", name, res, err)
		}
		w.held(t, 0, 0, 0)
	}
	// a slot that was reserved and never dispatched has nothing to watch
	r3 := w.remedyTo(t, 3, false)
	if _, err := w.writerA().OpenWatch(ctx(t), r3.openRequest()); !errors.Is(err, postremedy.ErrRefused) {
		t.Errorf("a remedy that was never dispatched: %v, want ErrRefused", err)
	}
	w.held(t, 0, 0, 0)
	if _, err := w.writerA().OpenWatch(ctx(t), good); err != nil {
		t.Fatalf("control: the remedy's own slot opens its watch: %v", err)
	}
	w.held(t, 1, 1, 0)
}

// REQ-SEC-004, INV-12: the tenant is the login's. A writer on tenant B's login that names tenant A's remedy finds no slot, and one that names tenant A on its request is refused by the Record; no tenant
// holds an event or a row afterwards. A writer on a login that is not Outcome's writes nothing either.
func TestOpenWatchOnAnotherTenantsLoginOrAnotherPowersLoginWritesNothing(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	wb := w.writer(w.outB, w.readB, 0)
	if _, err := wb.OpenWatch(ctx(t), r.openRequest()); err == nil {
		t.Fatal("tenant B's login opened tenant A's watch")
	}
	req := r.openRequest()
	req.TenantID = tenantB
	if _, err := wb.OpenWatch(ctx(t), req); !errors.Is(err, postremedy.ErrRefused) {
		t.Errorf("tenant B's login naming tenant A's remedy: %v, want ErrRefused", err)
	}
	w.held(t, 0, 0, 0)
	exec := w.writer(w.execA, w.readA, 0)
	if _, err := exec.OpenWatch(ctx(t), r.openRequest()); err == nil {
		t.Fatal("an Execution login opened a watch")
	}
	w.held(t, 0, 0, 0)
	if _, err := w.writerA().OpenWatch(ctx(t), r.openRequest()); err != nil {
		t.Fatalf("control: Outcome's own login opens it: %v", err)
	}
	w.held(t, 1, 1, 0)
}

// EC-E16, PERD 32.4: the Record comes first. If the append fails nothing is dispatched to the table: no row, no event, a typed error and an empty result.
func TestOpenWatchWhoseAppendFailsLeavesNothing(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	res, err := w.writer(w.outA, w.readA, 1).OpenWatch(ctx(t), r.openRequest())
	if !errors.Is(err, postremedy.ErrRecord) || res != (postremedy.OpenResult{}) {
		t.Fatalf("a refused append: %+v %v, want ErrRecord and an empty result", res, err)
	}
	w.held(t, 0, 0, 0)
	if _, err := w.writerA().OpenWatch(ctx(t), r.openRequest()); err != nil {
		t.Fatalf("control: the same request with a healthy Record opens the watch: %v", err)
	}
	w.held(t, 1, 1, 0)
}

// A1200 (migration 0067): the database refuses a watch of a remedy whose dispatch is not on the Record, and a watch whose opening event is earlier than that dispatch; neither leaves an event or a row.
func TestOpenWatchOfARemedyWithNoDispatchOnTheRecordWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.noDispatchEvent = true
	r := w.remedy(t, 1)
	if res, err := w.writerA().OpenWatch(ctx(t), r.openRequest()); !errors.Is(err, postremedy.ErrRefused) || res != (postremedy.OpenResult{}) {
		t.Fatalf("%+v %v, want ErrRefused and an empty result", res, err)
	}
	w.held(t, 0, 0, 0)
}

func TestOpenWatchBeforeTheRemedysDispatchWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.noDispatchEvent = true
	r := w.remedy(t, 1)
	w.clk.Advance(time.Minute)
	w.dispatchEvent(t, r.grant2) // the dispatch is on the Record one minute after the instant the writer's own clock gives the opening event
	early := clock.NewManual(base)
	wr := &postremedy.Writer{Pool: w.outA, Reader: w.readA, Rec: &chain.Appender{Clock: early, IDs: w.gen, Signers: w.signers}, Clock: early, IDs: w.gen, RollbackTimeout: 5 * time.Second}
	if res, err := wr.OpenWatch(ctx(t), r.openRequest()); !errors.Is(err, postremedy.ErrRefused) || res != (postremedy.OpenResult{}) {
		t.Fatalf("%+v %v, want ErrRefused and an empty result", res, err)
	}
	w.held(t, 0, 0, 0)
}

// A1207 (10): the window is milliseconds (`window_ms`, a bigint in the database), so a pack value that is not a whole second reaches the watch whole: the watch closes exactly that many
// milliseconds after the instant of its opening event.
func TestAWindowInMillisecondsThatIsNotAWholeSecondIsKeptWhole(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	req := r.openRequest()
	req.WindowMS = i64(1500)
	res, err := w.writerA().OpenWatch(ctx(t), req)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.ClosesAt.Sub(res.OpensAt); got != 1500*time.Millisecond {
		t.Fatalf("the watch is open for %v, want 1.5s", got)
	}
}
