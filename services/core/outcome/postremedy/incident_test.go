package postremedy_test

// OUT-06 slice 3, round 3 (A1129, A1133, A1134; REQ-VER-007, REQ-AUD-001; INV-37, INV-32; EC-E16): the incident is opened by its own exported operation, OpenIncident, run in the transaction that closes the
// watch with LATE_SUCCESS; a watch that has an incident is never closed with no late success, in the code and in the database, and the two never both happen: tested with two real concurrent
// transactions in both orders. SYNTHETIC data only.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
)

func incidentReq(o postremedy.OpenResult) postremedy.IncidentRequest {
	return postremedy.IncidentRequest{TenantID: tenantA, CorrelationID: corr, WatchID: o.WatchID, Unit: unit, Magnitude: 5}
}

// openIncident runs OpenIncident in a transaction of its own and commits it on success: the incident stays on an open watch, the state the exported operation alone can leave.
func (w *world) openIncident(t testing.TB, o postremedy.OpenResult) (postremedy.IncidentResult, error) {
	t.Helper()
	tx, err := w.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.writerA().OpenIncident(ctx(t), tx, incidentReq(o))
	if err != nil {
		_ = tx.Rollback(ctx(t))
		return postremedy.IncidentResult{}, err
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return res, nil
}

// waitUntilBlocked waits until some other session of the database waits for a lock: the two transactions of a test are then really interleaved, and the second one is behind the first.
func (w *world) waitUntilBlocked(t testing.TB) {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for {
		if w.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
			return
		}
		select {
		case <-c.Done():
			t.Fatal("the second transaction never waited for the first: the interleaving was not real")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// A1129, INV-37: closing a watch with no late success is refused when an incident exists on it, whatever the clock says: by the writer (ErrIncidentOnWatch), and by the database when the writer's own
// check is out of the way (SQLSTATE 23000, nothing written). The incident is read from the Record, as Trust reads it.
func TestCloseWithNoLateSuccessIsRefusedWhenAnIncidentExistsOnTheWatch(t *testing.T) {
	w, _, o := watched(t)
	inc, err := w.openIncident(t, o)
	if err != nil || inc.IncidentID == "" || inc.EventID == "" {
		t.Fatalf("OpenIncident: %+v %v", inc, err)
	}
	w.clk.Advance(2 * time.Hour) // the window is long over
	if res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil)); !errors.Is(err, postremedy.ErrIncidentOnWatch) || res != (postremedy.CloseResult{}) {
		t.Fatalf("a watch with an incident closed with no late success: %+v %v, want ErrIncidentOnWatch and an empty result", res, err)
	}
	w.held(t, 2, 1, 1) // the opening event, INCIDENT_OPENED
	// the database refuses it as well, with the writer's own check out of the way
	res, err := w.closeNoLateRaw(t, o)
	if !errors.Is(err, postremedy.ErrRefused) || res != (postremedy.CloseResult{}) {
		t.Fatalf("the database's own refusal: %+v %v, want ErrRefused (SQLSTATE 23000: the window is over, so it is the incident that refuses)", res, err)
	}
	w.held(t, 2, 1, 1)
	if row := w.watchRow(t, o.WatchID); row.State != "OPEN" {
		t.Fatalf("the watch is %s", row.State)
	}
	w.verifies(t, tenantA)
}

// closeNoLateRaw closes the watch with no late success in a transaction of its own through the test hook, which skips the writer's checks, and returns what the database made of it.
func (w *world) closeNoLateRaw(t testing.TB, o postremedy.OpenResult) (postremedy.CloseResult, error) {
	t.Helper()
	tx, err := w.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.writerA().CloseNoLateInTx(ctx(t), tx, closeReq(o, nil))
	if err != nil {
		_ = tx.Rollback(ctx(t))
		return postremedy.CloseResult{}, err
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return res, nil
}

// A1129, INV-37, REQ-AUD-001: with two real concurrent transactions, in both orders, an incident and a close with no late success are never both on the Record and in the tables.
func TestAnIncidentAndACloseWithNoLateSuccessAreNeverBothInEitherOrder(t *testing.T) {
	t.Run("the incident opens first and the close waits behind it", func(t *testing.T) {
		w, _, o := watched(t)
		w.clk.Advance(2 * time.Hour)
		txA, err := w.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.writerA().OpenIncident(ctx(t), txA, incidentReq(o)); err != nil {
			_ = txA.Rollback(ctx(t))
			t.Fatalf("OpenIncident: %v", err)
		}
		var wg sync.WaitGroup
		var res postremedy.CloseResult
		var cerr error
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, cerr = w.writerA().CloseWatch(ctx(t), closeReq(o, nil))
		}()
		w.waitUntilBlocked(t)
		if err := txA.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		if !errors.Is(cerr, postremedy.ErrIncidentOnWatch) || res != (postremedy.CloseResult{}) {
			t.Fatalf("the close behind an incident: %+v %v, want ErrIncidentOnWatch", res, cerr)
		}
		w.neverBoth(t, o, 1, 0)
	})
	t.Run("the close with no late success is first and the incident waits behind it", func(t *testing.T) {
		w, _, o := watched(t)
		w.clk.Advance(2 * time.Hour)
		txB, err := w.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.writerA().CloseNoLateInTx(ctx(t), txB, closeReq(o, nil)); err != nil {
			_ = txB.Rollback(ctx(t))
			t.Fatalf("the close: %v", err)
		}
		var wg sync.WaitGroup
		var ierr error
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			txA, err := w.outA.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
			if err != nil {
				ierr = err
				return
			}
			if _, ierr = w.writerA().OpenIncident(c, txA, incidentReq(o)); ierr != nil {
				_ = txA.Rollback(c)
				return
			}
			ierr = txA.Commit(c)
		}()
		w.waitUntilBlocked(t)
		if err := txB.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		if !errors.Is(ierr, postremedy.ErrNotOpen) {
			t.Fatalf("the incident behind a close: %v, want ErrNotOpen", ierr)
		}
		w.neverBoth(t, o, 0, 1)
	})
}

// neverBoth asserts the end state of the race: exactly the wanted number of incidents and of closes with no late success, never one of each, on the Record and in the tables, and a chain that verifies.
func (w *world) neverBoth(t testing.TB, o postremedy.OpenResult, incidents, closes int) {
	t.Helper()
	nIncidents := w.count(t, `SELECT count(*) FROM incident`)
	nCloses := w.count(t, `SELECT count(*) FROM post_remedy_watch WHERE state = 'CLOSED' AND result = 'NO_LATE_SUCCESS'`)
	nEvents := len(w.events(t, tenantA, "INCIDENT_OPENED"))
	nClosed := len(w.events(t, tenantA, "POST_REMEDY_WATCH_CLOSED"))
	if nIncidents != incidents || nCloses != closes || nEvents != incidents || nClosed != closes {
		t.Errorf("incidents %d (events %d), closes with no late success %d (events %d); want %d and %d", nIncidents, nEvents, nCloses, nClosed, incidents, closes)
	}
	if nIncidents > 0 && nCloses > 0 {
		t.Error("an incident and a close with no late success are both on a watch (A1129)")
	}
	if row := w.watchRow(t, o.WatchID); (closes == 0) != (row.State == "OPEN") {
		t.Errorf("the watch is %s", row.State)
	}
	w.verifies(t, tenantA)
}

// REQ-VER-007, A1129: OpenIncident is for an open watch of this tenant and nothing else; a refused call writes nothing in the caller's transaction, which the caller then rolls back.
func TestOpenIncidentRefusesWhatIsNotAnOpenWatchOfThisTenant(t *testing.T) {
	w, _, o := watched(t)
	call := func(q postremedy.IncidentRequest, wr *postremedy.Writer, pool interface {
		BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	}) error {
		tx, err := pool.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx(t)) }()
		_, err = wr.OpenIncident(ctx(t), tx, q)
		return err
	}
	good := incidentReq(o)
	for name, c := range map[string]struct {
		mutate func(*postremedy.IncidentRequest)
		want   error
	}{
		"a watch that was never opened": {func(q *postremedy.IncidentRequest) { q.WatchID = "prw_neveropened" }, postremedy.ErrNoSuchWatch},
		"a tenant":                      {func(q *postremedy.IncidentRequest) { q.TenantID = "tenant" }, postremedy.ErrRequest},
		"a correlation":                 {func(q *postremedy.IncidentRequest) { q.CorrelationID = "corr" }, postremedy.ErrRequest},
		"a watch id":                    {func(q *postremedy.IncidentRequest) { q.WatchID = "watch" }, postremedy.ErrRequest},
		"a unit":                        {func(q *postremedy.IncidentRequest) { q.Unit = "items" }, postremedy.ErrRequest},
		"a magnitude of zero":           {func(q *postremedy.IncidentRequest) { q.Magnitude = 0 }, postremedy.ErrRequest},
		"a magnitude above 2^53-1":      {func(q *postremedy.IncidentRequest) { q.Magnitude = 9007199254740992 }, postremedy.ErrRequest},
	} {
		q := good
		c.mutate(&q)
		if err := call(q, w.writerA(), w.outA); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if err := call(good, w.writer(w.outB, w.readB, 0), w.outB); err == nil {
		t.Error("tenant B's login opened an incident on tenant A's watch")
	}
	w.held(t, 1, 1, 0)
	if _, err := w.openIncident(t, o); err != nil {
		t.Fatalf("control: the good request opens the incident: %v", err)
	}
	// one incident per remedy: a second one is refused, as is one on a watch that closed
	if err := call(good, w.writerA(), w.outA); !errors.Is(err, postremedy.ErrConflict) {
		t.Errorf("a second incident of the same remedy: %v, want ErrConflict", err)
	}
	w2, _, o2, late := lateWatched(t)
	if _, err := w2.writerA().CloseWatch(ctx(t), closeReq(o2, &late)); err != nil {
		t.Fatal(err)
	}
	tx, err := w2.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := w2.writerA().OpenIncident(ctx(t), tx, incidentReq(o2)); !errors.Is(err, postremedy.ErrNotOpen) {
		t.Errorf("an incident on a watch that closed: %v, want ErrNotOpen", err)
	}
}
