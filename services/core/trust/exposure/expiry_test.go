package exposure_test

// TRU-17, A1130 (D1; REQ-TRU-014, REQ-EXE-009, REQ-VER-007, REQ-EXE-001; INV-32, INV-03, INV-17, INV-21): a reservation is made when Trust issues the grant, so a grant that expires unspent must give its
// room back. Trust does it at grant expiry, in one call that takes the grant's row lock, refuses a grant that was ever spent, moves the grant to the terminal state EXPIRED and releases the decision's
// reservation with the reason GRANT_EXPIRED (migration 0068). An expired grant can never be spent, and a spent grant can never be expired. SYNTHETIC data only; every instant is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

var (
	g0           = time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC) // a SYNTHETIC grant expiry
	beforeExpiry = g0.Add(-time.Second)
	afterExpiry  = g0.Add(time.Second)
)

// grant stands in for Trust's issue of a grant of a decision that is already an ALLOW: the row, with the expiry in its column and in the signed document.
func (w *world) grant(t *testing.T, tenant, decision, grantID string, expires time.Time) {
	t.Helper()
	at := expires.UTC().Format("2006-01-02T15:04:05.000Z")
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		SELECT $1, $2, d.decision_id, 'n_' || $1, jsonb_build_object('decision_id', d.decision_id, 'tenant_id', $2::text, 'correlation_id', $5::text, 'capability_id', 'cap.synth.write', 'target_ref', 'tgt_synth_1')
		   || jsonb_build_object('intent_hash', '`+testpg.FixtureIntentHash+`', 'policy_version', '`+testpg.FixturePolicyVersion+`', 'expires_at', $4::text), 'pol_1', '1', $6, 'k1', 'aa'
		FROM decision_record d WHERE d.tenant_id = $2 AND d.decision_id = $3`, grantID, tenant, decision, at, corr, expires); err != nil {
		t.Fatalf("grant %s: %v", grantID, err)
	}
}

func (w *world) status(t *testing.T, grantID string) string {
	t.Helper()
	var s string
	if err := w.admin.QueryRow(ctx(t), `SELECT status FROM decision_grant WHERE grant_id = $1`, grantID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// exec is Execution's own login of the tenant, the only login that spends a grant.
func (w *world) exec(t *testing.T, tenant string) *pgxpool.Pool {
	t.Helper()
	return testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", tenant)
}

// spend is what Execution's spend does to the grant and the spend record, in the SERIALIZABLE transaction it runs in: read the status, insert the spend, mark the grant SPENT. begin runs the first two;
// finish the third and the commit.
type spending struct {
	tx      pgx.Tx
	c       context.Context
	grantID string
}

func (w *world) beginSpend(t *testing.T, pool *pgxpool.Pool, grantID string) (*spending, string, error) {
	t.Helper()
	c := ctx(t)
	tx, err := pool.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		t.Fatal(err)
	}
	var status string
	if err := tx.QueryRow(c, `SELECT status FROM decision_grant WHERE grant_id = $1`, grantID).Scan(&status); err != nil {
		_ = tx.Rollback(c)
		return nil, "", err
	}
	if status != "ISSUED" {
		_ = tx.Rollback(c)
		return nil, status, nil
	}
	if _, err := tx.Exec(c, `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, grantID); err != nil {
		_ = tx.Rollback(c)
		return nil, status, err
	}
	return &spending{tx: tx, c: c, grantID: grantID}, status, nil
}

func (s *spending) finish() error {
	if _, err := s.tx.Exec(s.c, `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = $1`, s.grantID); err != nil {
		_ = s.tx.Rollback(s.c)
		return err
	}
	return s.tx.Commit(s.c)
}

func expireReq(grantID string, now time.Time) exposure.ExpireGrantRequest {
	return exposure.ExpireGrantRequest{TenantID: tenantA, CorrelationID: corr, GrantID: grantID, Now: now}
}

// A1130: an unspent grant that has expired gives its reservation back at once: the grant is EXPIRED, EXPOSURE_RELEASED carries the reason GRANT_EXPIRED, the room is free and usable.
func TestAnUnspentExpiredGrantReleasesItsReservationAndFreesTheRoom(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 600)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	w.grant(t, tenantA, "dec_aa02", "grt_aa02", g0.Add(time.Hour))
	w.allow(t, tenantA, "dec_aa03")
	m := w.meter(w.trustA, 0)
	if _, err := m.Reserve(ctx(t), reserveReq("dec_aa03", 600)); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("before the expiry: got %v, want ErrEnvelopeExceeded", err)
	}

	rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, afterExpiry)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Handled) != 1 || rep.Handled[0].GrantID != "grt_aa01" || rep.Handled[0].DecisionID != "dec_aa01" || rep.Handled[0].Action != exposure.ExpiredReleased {
		t.Fatalf("report %+v, want grt_aa01 expired and released", rep)
	}
	if s := w.status(t, "grt_aa01"); s != "EXPIRED" {
		t.Fatalf("grt_aa01 is %s, want EXPIRED", s)
	}
	if s := w.status(t, "grt_aa02"); s != "ISSUED" {
		t.Fatalf("grt_aa02 is %s, want ISSUED: it has not expired", s)
	}
	evs := w.events(t, tenantA, evReleased)
	if len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want 1", len(evs))
	}
	e := evs[0]
	if e.WrittenBy != "core-trust" || e.Actor != "core-trust" || e.Column != "4.4" || e.ObjectRef != "dec_aa01" || e.Correlation != corr || rep.Handled[0].ExposureEventID != e.ID {
		t.Fatalf("the event is %+v", e)
	}
	var p contracts.RecordEventV4ExposureReleasedPayload
	decodeStrict(t, e.Payload, &p)
	want := contracts.RecordEventV4ExposureReleasedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 600, Reason: contracts.RecordEventV4ExposureReleasedPayloadReasonGRANTEXPIRED, UsedMagnitude: 300, LimitMagnitude: 1000}
	if p != want {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if res, err := m.Reserve(ctx(t), reserveReq("dec_aa03", 600)); err != nil || res.Used != 900 {
		t.Fatalf("after the expiry: %+v, %v; want the room usable (used 900)", res, err)
	}
	w.verifies(t, tenantA)
}

// The expiry is inclusive (expires_at <= now) and never early: one millisecond before the expiry the grant is refused and nothing moves.
func TestAGrantIsExpiredAtItsExpiryAndNeverBefore(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	m := w.meter(w.trustA, 0)
	if _, err := m.ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", g0.Add(-time.Millisecond))); !errors.Is(err, exposure.ErrGrantNotExpirable) {
		t.Fatalf("a millisecond early: got %v, want ErrGrantNotExpirable", err)
	}
	if rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, beforeExpiry); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("a sweep before the expiry: %+v, %v; want nothing", rep, err)
	}
	if s := w.status(t, "grt_aa01"); s != "ISSUED" || w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatalf("grant %s, %d release rows: something moved before the expiry", s, w.count(t, "exposure_release"))
	}
	res, err := m.ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", g0))
	if err != nil || !res.GrantExpired || !res.RoomReleased || res.EventID == "" || res.Used != 0 {
		t.Fatalf("exactly at the expiry: %+v, %v; want the grant expired and the room released", res, err)
	}
}

// A1130: a grant that was spent can never be expired and its room is never given back by the expiry: the spend is the effect.
func TestASpentGrantIsNeverExpiredAndItsRoomStaysTaken(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	sp, _, err := w.beginSpend(t, w.exec(t, tenantA), "grt_aa01")
	if err != nil || sp == nil {
		t.Fatalf("begin spend: %v", err)
	}
	if err := sp.finish(); err != nil {
		t.Fatal(err)
	}
	if rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, afterExpiry); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("a sweep after a spend: %+v, %v; want nothing", rep, err)
	}
	if _, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry)); !errors.Is(err, exposure.ErrGrantNotExpirable) {
		t.Fatalf("a spent grant: got %v, want ErrGrantNotExpirable", err)
	}
	if s := w.status(t, "grt_aa01"); s != "SPENT" {
		t.Fatalf("the grant is %s, want SPENT", s)
	}
	if used, _ := w.used(t, w.trustA); used != 300 || w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatalf("used %d, %d release rows: the room of a spent grant moved", used, w.count(t, "exposure_release"))
	}
}

// The grant row lock decides a race: Execution's spend and Trust's expiry of the same grant at the same moment. Exactly one wins, in either order, and the loser changes nothing.
func TestASpendAndAnExpiryOfTheSameGrantHaveExactlyOneWinner(t *testing.T) {
	t.Run("the spend is in flight when the expiry arrives", func(t *testing.T) {
		w := newWorld(t)
		w.envelope(t, tenantA, unit, 1000)
		w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
		w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
		sp, _, err := w.beginSpend(t, w.exec(t, tenantA), "grt_aa01")
		if err != nil || sp == nil {
			t.Fatalf("begin spend: %v", err)
		}
		if _, err := sp.tx.Exec(sp.c, `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = 'grt_aa01'`); err != nil { // the spend holds the grant's row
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
		if err := sp.tx.Commit(sp.c); err != nil {
			t.Fatal(err)
		}
		a := <-done
		if !errors.Is(a.err, exposure.ErrGrantNotExpirable) {
			t.Fatalf("expiry: %+v, %v; want ErrGrantNotExpirable (the spend won)", a.res, a.err)
		}
		if s := w.status(t, "grt_aa01"); s != "SPENT" || w.count(t, "exposure_release") != 0 {
			t.Fatalf("grant %s, %d release rows: the loser changed something", s, w.count(t, "exposure_release"))
		}
	})
	t.Run("the expiry is in flight when the spend arrives", func(t *testing.T) {
		w := newWorld(t)
		w.envelope(t, tenantA, unit, 1000)
		w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
		w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
		c := ctx(t)
		tx, err := w.trustA.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		res, err := w.meter(w.trustA, 0).ReleaseExpiredGrantIn(c, tx, expireReq("grt_aa01", afterExpiry)) // holds the grant's row, not yet committed
		if err != nil || !res.GrantExpired {
			t.Fatalf("expiry: %+v, %v", res, err)
		}
		// Execution's spend, in its own transaction: it reads the grant as ISSUED (the expiry is not committed), inserts its spend (the foreign key waits for the row the expiry holds) and cannot
		// commit after the expiry did
		fin := make(chan error, 1)
		go func() {
			sp, _, err := w.beginSpend(t, w.exec(t, tenantA), "grt_aa01")
			if err != nil || sp == nil {
				fin <- err
				return
			}
			fin <- sp.finish()
		}()
		waitForALockWaiter(t, w)
		if err := tx.Commit(c); err != nil {
			t.Fatal(err)
		}
		if err := <-fin; err == nil {
			t.Fatal("the spend committed after the expiry did: both won")
		}
		if s := w.status(t, "grt_aa01"); s != "EXPIRED" || w.count(t, "grant_spend") != 0 {
			t.Fatalf("grant %s, %d spend rows: want EXPIRED and no spend", s, w.count(t, "grant_spend"))
		}
	})
}

// A1130: an expired grant can never be spent afterwards: the status is final (the table's guard), and Execution's read of the status finds it is not ISSUED.
func TestAnExpiredGrantCanNeverBeSpentAfterwards(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	if _, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry)); err != nil {
		t.Fatal(err)
	}
	ex := w.exec(t, tenantA)
	sp, status, err := w.beginSpend(t, ex, "grt_aa01")
	if err != nil || sp != nil || status != "EXPIRED" {
		t.Fatalf("Execution reads the grant: %v %s %v; want EXPIRED and no spend", sp, status, err)
	}
	if _, err := ex.Exec(ctx(t), `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = 'grt_aa01'`); err == nil {
		t.Fatal("an EXPIRED grant was marked SPENT")
	}
	if w.count(t, "grant_spend") != 0 {
		t.Fatal("a spend row exists for an expired grant")
	}
}

// INV-21: a replay (the sweep run twice, the same grant named twice) writes nothing twice.
func TestAReplayOfAGrantExpiryWritesNothingTwice(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	d := w.driver(tenantA)
	if rep, err := d.ProcessExpiredGrants(ctx(t), tenantA, afterExpiry); err != nil || len(rep.Handled) != 1 {
		t.Fatalf("first run: %+v, %v", rep, err)
	}
	if rep, err := d.ProcessExpiredGrants(ctx(t), tenantA, afterExpiry); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("second run: %+v, %v; want nothing left to do", rep, err)
	}
	again, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry))
	if err != nil || !again.Replayed || again.EventID != "" || again.GrantExpired || again.RoomReleased {
		t.Fatalf("the same grant again: %+v, %v; want Replayed, nothing moved, no event", again, err)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want 1", len(evs))
	}
	if n := w.count(t, "exposure_release"); n != 1 {
		t.Fatalf("%d release rows, want 1", n)
	}
}

// INV-12, REQ-SEC-004: another tenant's grant is not found by this tenant's login, and a sweep for another tenant on this login finds nothing.
func TestAnotherTenantsGrantIsNeverExpired(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.envelope(t, tenantB, unit, 1000)
	w.reserved(t, tenantB, w.trustB, "dec_bb01", 400)
	w.grant(t, tenantB, "dec_bb01", "grt_bb01", g0)
	if _, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_bb01", afterExpiry)); !errors.Is(err, exposure.ErrNoGrant) {
		t.Fatalf("tenant B's grant on tenant A's login: got %v, want ErrNoGrant", err)
	}
	if rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantB, afterExpiry); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("a sweep for tenant B on tenant A's login: %+v, %v; want nothing", rep, err)
	}
	if s := w.status(t, "grt_bb01"); s != "ISSUED" || w.count(t, "exposure_release") != 0 {
		t.Fatalf("grant %s, %d release rows: tenant B's grant moved", s, w.count(t, "exposure_release"))
	}
	if rep, err := w.driver(tenantB).ProcessExpiredGrants(ctx(t), tenantB, afterExpiry); err != nil || len(rep.Handled) != 1 {
		t.Fatalf("tenant B's own sweep: %+v, %v", rep, err)
	}
	if used, _ := w.used(t, w.trustA); used != 0 {
		t.Fatalf("tenant A's meter reads %d", used)
	}
}

// Only the reservation made for THAT grant's decision is released.
func TestOnlyTheReservationOfTheExpiredGrantsDecisionIsReleased(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 100)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 200)
	w.reserved(t, tenantA, w.trustA, "dec_aa03", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	w.grant(t, tenantA, "dec_aa02", "grt_aa02", g0)
	w.grant(t, tenantA, "dec_aa03", "grt_aa03", g0.Add(time.Hour))
	if _, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa02", afterExpiry)); err != nil {
		t.Fatal(err)
	}
	evs := w.events(t, tenantA, evReleased)
	if len(evs) != 1 || evs[0].ObjectRef != "dec_aa02" {
		t.Fatalf("events %+v, want one for dec_aa02", evs)
	}
	if used, _ := w.used(t, w.trustA); used != 400 {
		t.Fatalf("used %d, want 400 (100 and 300 stay)", used)
	}
	if s := w.status(t, "grt_aa01"); s != "ISSUED" {
		t.Fatalf("grt_aa01 is %s: only the named grant moves", s)
	}
}

// One reservation per decision: a decision with several grants gives its room back only when none of them is spent or still live. A spent sibling keeps the room (the effect may exist); an unexpired
// sibling keeps it until it expires too, and the last one to expire releases it, once.
func TestADecisionWithSeveralGrantsReleasesItsRoomOnlyWhenNoneIsSpentOrLive(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 200)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01a", g0)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01b", g0)
	w.grant(t, tenantA, "dec_aa02", "grt_aa02a", g0)
	w.grant(t, tenantA, "dec_aa02", "grt_aa02b", g0)
	sp, _, err := w.beginSpend(t, w.exec(t, tenantA), "grt_aa02b")
	if err != nil || sp == nil {
		t.Fatalf("begin spend: %v", err)
	}
	if err := sp.finish(); err != nil {
		t.Fatal(err)
	}
	rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, afterExpiry)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]exposure.Action{}
	released := 0
	for _, h := range rep.Handled {
		got[h.GrantID] = h.Action
		if h.Action == exposure.ExpiredReleased {
			released++
		}
	}
	if len(rep.Handled) != 3 || released != 1 || got["grt_aa01b"] != exposure.ExpiredReleased || got["grt_aa01a"] != exposure.ExpiredKept || got["grt_aa02a"] != exposure.ExpiredKept {
		t.Fatalf("report %+v: want grt_aa01a kept, grt_aa01b releasing dec_aa01, grt_aa02a kept (its sibling was spent)", rep)
	}
	evs := w.events(t, tenantA, evReleased)
	if len(evs) != 1 || evs[0].ObjectRef != "dec_aa01" {
		t.Fatalf("events %+v, want exactly one, for dec_aa01", evs)
	}
	if used, _ := w.used(t, w.trustA); used != 200 {
		t.Fatalf("used %d, want 200 (dec_aa02's room stays: a grant of it was spent)", used)
	}
}

// A grant whose decision reserved nothing still moves to EXPIRED when named, and writes no event (there is no room to give back); the sweep leaves it alone.
func TestAnExpiredGrantOfADecisionWithNoReservationReleasesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.allow(t, tenantA, "dec_aa01")
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	if rep, err := w.driver(tenantA).ProcessExpiredGrants(ctx(t), tenantA, afterExpiry); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("the sweep: %+v, %v; want nothing: the decision holds no room", rep, err)
	}
	res, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry))
	if err != nil || !res.GrantExpired || res.RoomReleased || res.EventID != "" {
		t.Fatalf("%+v, %v; want the grant expired, nothing released, no event", res, err)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 0 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want none", len(evs))
	}
}

// A reservation that is held late (a late success was recorded for it) is not given back by the expiry of a grant either.
func TestAnExpiryDoesNotReleaseAReservationThatIsHeldLate(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	if _, err := w.meter(w.trustA, 0).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: unit, Magnitude: 100}); err != nil {
		t.Fatal(err)
	}
	res, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry))
	if err != nil || !res.GrantExpired || res.RoomReleased {
		t.Fatalf("%+v, %v; want the grant expired and the room kept", res, err)
	}
	if used, _ := w.used(t, w.trustA); used != 300 || w.count(t, "exposure_release") != 0 {
		t.Fatalf("used %d: the room of a late-held reservation moved", used)
	}
}

// EC-E16, PERD 32.4: if the append fails, nothing else happens: the grant stays ISSUED, no release row, no event.
func TestAForcedAppendFailureRollsBackTheGrantExpiry(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	if _, err := w.meter(w.trustA, 1).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry)); !errors.Is(err, exposure.ErrRecord) {
		t.Fatalf("got %v, want ErrRecord", err)
	}
	if s := w.status(t, "grt_aa01"); s != "ISSUED" || w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatalf("grant %s, %d release rows: the expiry was not rolled back", s, w.count(t, "exposure_release"))
	}
	if _, err := w.meter(w.trustA, 0).ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", afterExpiry)); err != nil {
		t.Fatalf("the same expiry after the failure: %v", err)
	}
}

// The time comes in as a parameter from Trust's clock: a request with no time, or a call with no deadline, is refused before any statement.
func TestAGrantExpiryNeedsATimeAndADeadline(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.grant(t, tenantA, "dec_aa01", "grt_aa01", g0)
	m := w.meter(w.trustA, 0)
	if _, err := m.ReleaseExpiredGrant(ctx(t), expireReq("grt_aa01", time.Time{})); !errors.Is(err, exposure.ErrRequest) {
		t.Fatalf("no time: got %v, want ErrRequest", err)
	}
	if _, err := m.ReleaseExpiredGrant(ctx(t), exposure.ExpireGrantRequest{TenantID: tenantA, CorrelationID: corr, GrantID: "not a grant", Now: afterExpiry}); !errors.Is(err, exposure.ErrRequest) {
		t.Fatalf("a malformed grant id: got %v, want ErrRequest", err)
	}
	if _, err := m.ReleaseExpiredGrant(context.Background(), expireReq("grt_aa01", afterExpiry)); !errors.Is(err, exposure.ErrConfig) {
		t.Fatalf("no deadline: got %v, want ErrConfig", err)
	}
	if _, err := (exposure.Driver{Rows: exposure.PoolRows{Pool: w.readA}, Meter: m}).ProcessExpiredGrants(ctx(t), tenantA, time.Time{}); !errors.Is(err, exposure.ErrRequest) {
		t.Fatalf("a sweep with no time: got %v, want ErrRequest", err)
	}
	if s := w.status(t, "grt_aa01"); s != "ISSUED" {
		t.Fatalf("grant %s", s)
	}
}

// The third reason is released by the grant's expiry and by nothing else: a ReleaseRequest that names it is refused before any statement, and the database function refuses it too.
func TestAReleaseRequestCannotNameTheGrantExpiredReason(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	for _, reason := range []exposure.Reason{exposure.GrantExpired, exposure.GrantVoided} { // A1182: the void reason is the expiry sweep's too
		if _, err := w.meter(w.trustA, 0).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: reason}); !errors.Is(err, exposure.ErrRequest) {
			t.Fatalf("%s: got %v, want ErrRequest", reason, err)
		}
	}
	if w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("something was released")
	}
}
