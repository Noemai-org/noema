package ledger_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// spentNothing holds that a commitment refused at its window check wrote nothing: no spend, no idempotency record, no spend or dispatch event, and the grant still ISSUED.
func spentNothing(t *testing.T, w *world, g controller.Grant, key string) {
	t.Helper()
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g.GrantID); n != 0 {
		t.Fatalf("grant_spend rows = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM idempotency_record WHERE idempotency_key = $1`, key); n != 0 {
		t.Fatalf("idempotency records = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE object_ref = $1 AND event_type IN ('GRANT_SPENT', 'DISPATCH_ATTEMPTED')`, g.GrantID); n != 0 {
		t.Fatalf("GRANT_SPENT/DISPATCH_ATTEMPTED events = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE grant_id = $1 AND status = 'ISSUED'`, g.GrantID); n != 1 {
		t.Fatal("the refused commitment changed the grant's status")
	}
}

// SR condition 2 on noema#1857 (ING-17 (b), A2079, INV-03): an expires_at that does not parse is no window, so the commitment spends nothing. A check that reads a parse
// failure as "no expiry" would spend it.
func TestTheCommitmentRefusesAGrantWhoseExpiryDoesNotParse(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	g.ExpiresAt = "SYNTHETIC-not-a-time"
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Grant: g, IdempotencyKey: "idem-expired-2", LogicalAction: "ESCALATE_CASE"})
	if err != nil || res.Spent || !res.Expired {
		t.Fatalf("the commitment of a grant whose expiry does not parse: %+v, %v; want Expired and nothing spent", res, err)
	}
	spentNothing(t, w, g, "idem-expired-2")
}

// SR condition 3 on noema#1857 (ING-17 (b), A2079; decision-grant.v1 not_before and expires_at; INV-03): the commitment checks the grant's whole window, as E2 does,
// not_before <= now < expires_at. A grant that is not valid yet when the spend transaction runs (a clock that moved back since E2) is refused, and nothing is spent.
func TestTheCommitmentRefusesAGrantThatIsNotValidYet(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	g.NotBefore = w.clk.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Grant: g, IdempotencyKey: "idem-expired-3", LogicalAction: "ESCALATE_CASE"})
	if err != nil || res.Spent || !res.Expired {
		t.Fatalf("the commitment of a grant not valid until %s, at %v: %+v, %v; want refused as outside its window and nothing spent", g.NotBefore, w.clk.Now(), res, err)
	}
	spentNothing(t, w, g, "idem-expired-3")
}
