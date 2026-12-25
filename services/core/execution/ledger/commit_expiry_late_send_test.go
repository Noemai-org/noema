package ledger_test

// ING-17 red tests (design v4.3 §11.1, §11.2, §22.5 items 1 and 2; rulings A2079, A2080). Each proves a gap in main's code with a failing test; nothing here fixes it.
// All data is SYNTHETIC (AGENT-25): the tenant, the grant, the clock and the target are the ledger rig's own synthetic values (world_test.go).

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// advance moves the synthetic clock forward by d at once: the process "freezes" for d (a machine pause) and wakes with the clock past it. SYNTHETIC (AGENT-25).
func (c *tickClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// pastExpiry is how far the frozen process sleeps: the rig's grants expire one hour after issue (world.issueSigned), so two hours is past any expiry the rig sets. It is
// no setting of the product (A2101): it is only "longer than the grant's own lifetime".
const pastExpiry = 2 * time.Hour

// ING-17 (b), A2079, design v4.3 §11.1 step 1, §22.5 item 2, INV-03: the commitment (E8, Ledger.Spend) checks that the grant is unexpired, in its own transaction. A grant that
// was valid when the Controller read it at E2 and has expired by the time the spend transaction runs is refused: nothing is spent, no idempotency record is written, no Record
// event says it was spent or dispatched, and the grant stays ISSUED (for the Controller to void as EXPIRED).
func TestTheCommitmentRefusesAGrantThatExpiredAfterE2(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1) // expires one hour after issue, by the synthetic clock
	w.clk.advance(pastExpiry)
	if exp, err := time.Parse(time.RFC3339, g.ExpiresAt); err != nil || w.clk.Now().Before(exp) {
		t.Fatalf("rig: the clock %v is not past the grant's expiry %q (%v)", w.clk.Now(), g.ExpiresAt, err)
	}
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Grant: g, IdempotencyKey: "idem-expired-1", LogicalAction: "ESCALATE_CASE"})
	if err == nil && res.Spent {
		t.Fatalf("the commitment spent a grant that expired at %s, at %v: %+v (A2079: the spend transaction must check expiry again)", g.ExpiresAt, w.clk.Now(), res)
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g.GrantID); n != 0 {
		t.Fatalf("grant_spend rows for the expired grant = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM idempotency_record WHERE idempotency_key = 'idem-expired-1'`); n != 0 {
		t.Fatalf("idempotency records for the expired grant = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE object_ref = $1 AND event_type IN ('GRANT_SPENT', 'DISPATCH_ATTEMPTED')`, g.GrantID); n != 0 {
		t.Fatalf("GRANT_SPENT/DISPATCH_ATTEMPTED events for the expired grant = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE grant_id = $1 AND status = 'ISSUED'`, g.GrantID); n != 1 {
		t.Fatal("the refused commitment changed the grant's status")
	}
}

// ING-17 (b), A2079, design v4.3 §11.1, INV-03, EC-E03: the same gap through the Controller. E2 passes; the clock then moves past the grant's expiry during the slow steps
// before the commitment (here, at the last boundary before E8's transaction); the commitment must refuse it, so nothing is spent and nothing reaches the target.
func TestAGrantThatExpiresBetweenE2AndTheCommitmentIsNeverSpentOrSent(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	w.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointInSpendBeforeCommit {
			w.clk.advance(pastExpiry) // the outside reads and the revalidation were slow; the grant expired before the spend's transaction begins
		}
		return nil
	}
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	w.ctl.Boundary = nil
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if n := w.target.count(); n != 0 {
		t.Fatalf("the target received %d write(s) for a grant that expired before its commitment, want 0 (outcome %+v)", n, out)
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g.GrantID); n != 0 {
		t.Fatalf("grant_spend rows for the expired grant = %d, want 0", n)
	}
	if out.Void != controller.VoidExpired {
		t.Fatalf("outcome %+v, want the grant voided as %s", out, controller.VoidExpired)
	}
}

// caseTarget is a SYNTHETIC mock-case: it counts every write request that reaches it on the wire (its own log, never the connector's report) and answers 503, so the attempt is
// OUTCOME_UNKNOWN and nothing else is assumed.
func caseTarget(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var writes atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writes.Add(1)
		}
		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusServiceUnavailable)
		_, _ = rw.Write([]byte(`{"error":{"code":"SYNTHETIC_UNAVAILABLE","retryable":false,"details":[]}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &writes
}

// ING-17 (a), A2080, design v4.3 §11.2, §22.5 item 1, INV-03, AGENT-08: the late send. The commitment is made while the grant is valid; the process then freezes past the
// grant's expiry (the only deadline a commitment carries today) before E9 sends. A commitment's send-by time must be the network call's own deadline, so a process that
// wakes late fails before it sends: the target receives no request. The connector is the real one (bridge.CaseDispatcher over the synthetic mock-case client), so the
// test reads what reaches the wire, not what the Controller decided to call.
func TestACommitmentThatWakesAfterItsDeadlineSendsNothing(t *testing.T) {
	w := newWorld(t)
	srv, writes := caseTarget(t)
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("SYNTHETIC-test-credential\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cc, err := synthetic_tushe.NewCaseClient(srv.URL, tokenFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.ctl.Out = bridge.CaseDispatcher{Case: cc}
	w.bind.params["created_by_intent"] = "int_SYNTHETIC_1" // mock-case's create needs it; the grant's params hash is taken over this map at issue
	g := w.issue(t, 1)
	exp, err := time.Parse(time.RFC3339, g.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	var committedAt time.Time
	w.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterSpend {
			committedAt = w.clk.Now()
			w.clk.advance(pastExpiry) // the process froze after the commitment and wakes past the grant's expiry
		}
		return nil
	}
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	w.ctl.Boundary = nil
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if committedAt.IsZero() || !committedAt.Before(exp) {
		t.Fatalf("rig: the commitment was not made before the grant's expiry (committed %v, expiry %v, outcome %+v)", committedAt, exp, out)
	}
	if n := writes.Load(); n != 0 {
		t.Fatalf("the target received %d write request(s) after the commitment's deadline %v (the clock read %v after the run), want 0 (outcome %+v)", n, exp, w.clk.Now(), out)
	}
}
