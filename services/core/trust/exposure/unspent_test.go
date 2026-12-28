package exposure_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

// A1158, REQ-TRU-014, INV-32: the sweep gives back the reservation of ANY grant that ended unspent, whoever moved it to EXPIRED or VOID (migration 0012 lets execution_rw do either). The grant's
// status is left as the other power set it; only the room moves, with the reason GRANT_EXPIRED.
func TestAGrantEndedUnspentByExecutionReleasesItsRoomWhoeverSetIt(t *testing.T) {
	for _, status := range []string{"EXPIRED", "VOID"} {
		t.Run(status, func(t *testing.T) {
			w := newWorld(t)
			w.envelope(t, tenantA, unit, 1000)
			w.reserved(t, tenantA, w.trustA, "dec_aa01", 600)
			w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0.Add(24*time.Hour)) // not yet at its expiry: Execution ended it
			if _, err := w.exec(t, tenantA).Exec(ctx(t), `UPDATE decision_grant SET status = $1 WHERE grant_id = 'grt_aa01'`, status); err != nil {
				t.Fatalf("Execution sets %s: %v", status, err)
			}
			rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, beforeExpiry)
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Handled) != 1 || rep.Handled[0].GrantID != "grt_aa01" || rep.Handled[0].Action != exposure.ExpiredReleased {
				t.Fatalf("report %+v, want grt_aa01 released", rep)
			}
			if s := w.status(t, "grt_aa01"); s != status {
				t.Fatalf("the grant is %s, want %s (Trust moves only the room)", s, status)
			}
			evs := w.events(t, tenantA, evReleased)
			if len(evs) != 1 || w.count(t, "exposure_release") != 1 {
				t.Fatalf("%d EXPOSURE_RELEASED events, %d release rows, want one each", len(evs), w.count(t, "exposure_release"))
			}
			wantReason := map[string]string{"EXPIRED": "GRANT_EXPIRED", "VOID": "GRANT_VOIDED"}[status] // A1182: a void is its own reason
			if !strings.Contains(evs[0].Payload, `"reason":"`+wantReason+`"`) && !strings.Contains(evs[0].Payload, `"reason": "`+wantReason+`"`) {
				t.Fatalf("the EXPOSURE_RELEASED payload %s does not carry the reason %s", evs[0].Payload, wantReason)
			}
			var row string
			if err := w.admin.QueryRow(ctx(t), `SELECT reason FROM exposure_release WHERE decision_id = 'dec_aa01'`).Scan(&row); err != nil || row != wantReason {
				t.Fatalf("release row reason %q, %v; want %s", row, err, wantReason)
			}
			if used, _ := w.used(t, w.trustA); used != 0 {
				t.Fatalf("used %d, want 0", used)
			}
			// a second sweep is a replay: nothing more
			if rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, afterExpiry); err != nil || len(rep.Handled) != 0 {
				t.Fatalf("second sweep %+v, %v; want nothing", rep, err)
			}
			w.verifies(t, tenantA)
		})
	}
}

// A1169 (never spent is read from grant_spend): a grant that holds a spend row is spent whatever its status says, so its room is never released, and the sweep does not offer it.
func TestAnUnspentGrantIsReadFromTheSpendLedgerAndNotFromTheStatus(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = 'grt_aa01'`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(t, tenantA).Exec(ctx(t), `UPDATE decision_grant SET status = 'VOID' WHERE grant_id = 'grt_aa01'`); err != nil { // a spent grant that says VOID
		t.Fatal(err)
	}
	if rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, afterExpiry); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("sweep %+v, %v; want nothing: the spend record says spent", rep, err)
	}
	if _, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry)); !errors.Is(err, exposure.ErrGrantNotExpirable) {
		t.Fatalf("a grant with a spend row: got %v, want ErrGrantNotExpirable", err)
	}
	if w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("the room of a spent grant was released")
	}
}

// A1169 (the release takes the grant's row lock, the one a spend's foreign key conflicts with): the release of a grant that Execution ended waits for a transaction that holds that row, and
// then reads the spend record; it never decides on a read made before the lock.
func TestTheReleaseOfAnEndedGrantTakesTheGrantRowLockBeforeItReadsTheLedger(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	if _, err := w.exec(t, tenantA).Exec(ctx(t), `UPDATE decision_grant SET status = 'VOID' WHERE grant_id = 'grt_aa01'`); err != nil {
		t.Fatal(err)
	}
	tx, err := w.admin.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT 1 FROM decision_grant WHERE grant_id = 'grt_aa01' FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		res exposure.ExpiryResult
		err error
	}
	done := make(chan answer, 1)
	go func() {
		res, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry))
		done <- answer{res, err}
	}()
	waitForALockWaiter(t, w)
	select {
	case a := <-done:
		t.Fatalf("the release finished while another transaction held the grant row: %+v, %v", a.res, a.err)
	default:
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if a := <-done; a.err != nil || !a.res.RoomReleased {
		t.Fatalf("after the lock was let go: %+v, %v; want the room released", a.res, a.err)
	}
}

// A1169 (a released grant never returns to ISSUED): once the room of an ended grant is released, no login moves the grant back, neither Execution nor the owner (decision_grant_guard, 0014: EXPIRED and VOID
// are final), and the room stays released.
func TestAGrantWhoseRoomWasReleasedNeverReturnsToIssued(t *testing.T) {
	for _, status := range []string{"EXPIRED", "VOID"} {
		t.Run(status, func(t *testing.T) {
			w := newWorld(t)
			w.envelope(t, tenantA, unit, 1000)
			w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
			w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
			exec := w.exec(t, tenantA)
			if _, err := exec.Exec(ctx(t), `UPDATE decision_grant SET status = $1 WHERE grant_id = 'grt_aa01'`, status); err != nil {
				t.Fatal(err)
			}
			if _, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry)); err != nil {
				t.Fatal(err)
			}
			for who, pool := range map[string]*pgxpool.Pool{"execution_rw": exec, "the owner": w.admin} {
				if _, err := pool.Exec(ctx(t), `UPDATE decision_grant SET status = 'ISSUED' WHERE grant_id = 'grt_aa01'`); err == nil {
					t.Fatalf("%s moved a released grant back to ISSUED", who)
				}
			}
			if s := w.status(t, "grt_aa01"); s != status || w.count(t, "exposure_release") != 1 {
				t.Fatalf("grant %s, %d release rows", s, w.count(t, "exposure_release"))
			}
		})
	}
}
