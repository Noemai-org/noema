package db_test

// TRU-17, migration 0068 (A1130, A1134, A1131; REQ-TRU-014, REQ-SEC-004, REQ-AUD-001, REQ-EXE-001; INV-32, INV-03, INV-17, INV-12, INV-21; AGENT-15; Tier 1, a migration): a reservation is made when
// Trust issues the grant, so a grant that expires unspent gives its room back (a third release reason, GRANT_EXPIRED, in ONE call that locks the grant, refuses a spent grant and moves the grant to
// EXPIRED); and a real effect above its reservation is recorded as excess even past the cap, which the meter then counts. Real logins against a real PostgreSQL. All data is SYNTHETIC.

import (
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

type xpWorld struct {
	*cfWorld
	dsn     string
	outcome *pgxpool.Pool
	orch    *pgxpool.Pool
	evid    *pgxpool.Pool
}

func newXpWorld(t *testing.T) *xpWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	cf := &cfWorld{admin: admin, trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a"), trustB: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_b"),
		execA: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")}
	return &xpWorld{cfWorld: cf, dsn: dsn, outcome: testpg.TenantLogin(t, admin, dsn, "outcome_rw", "ten_a"), orch: testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", "ten_a"),
		evid: testpg.TenantLogin(t, admin, dsn, "evidence_rw", "ten_a")}
}

var xpExpiry = time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC) // a SYNTHETIC grant expiry

// grant stands in for Trust's issue of a grant of an existing ALLOW decision.
func (w *xpWorld) grant(t *testing.T, tenant, decision, grantID string) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		SELECT $1, $2, d.decision_id, 'n_' || $1, jsonb_build_object('decision_id', d.decision_id, 'tenant_id', $2::text) || `+testpg.GrantBoundSQL+`, 'pol_1', '1', $4, 'k1', 'aa'
		FROM decision_record d WHERE d.tenant_id = $2 AND d.decision_id = $3`, grantID, tenant, decision, xpExpiry); err != nil {
		t.Fatalf("grant %s: %v", grantID, err)
	}
}

type expired struct {
	Decision                   string
	Unit                       *string
	Magnitude, Used, Limit     *int64
	GrantExpired, RoomReleased bool
}

func (w *xpWorld) expire(t *testing.T, pool *pgxpool.Pool, grant string, now time.Time) (expired, error) {
	t.Helper()
	var e expired
	err := pool.QueryRow(ctx(t), `SELECT decision_id, unit, magnitude, used_magnitude, limit_magnitude, grant_expired, room_released FROM exposure_release_expired_grant($1, $2)`, grant, now).
		Scan(&e.Decision, &e.Unit, &e.Magnitude, &e.Used, &e.Limit, &e.GrantExpired, &e.RoomReleased)
	return e, err
}

func (w *xpWorld) status(t *testing.T, grant string) string {
	t.Helper()
	var s string
	if err := w.admin.QueryRow(ctx(t), `SELECT status FROM decision_grant WHERE grant_id = $1`, grant).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (w *xpWorld) metered(t *testing.T) {
	t.Helper()
	if err := w.envelope("ten_a", unitItems, 1000); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.reserveAs("ten_a", unitItems, 600, "dec_1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.reserveAs("ten_a", unitItems, 300, "dec_2"); err != nil {
		t.Fatal(err)
	}
	w.grant(t, "ten_a", "dec_1", "grt_1")
	w.grant(t, "ten_a", "dec_2", "grt_2")
}

// The file name is the contract (the number is a claim, A34): the upgrade tests find it by name.
func TestTheGrantExpiryMigrationIsInTheForwardOnlySet(t *testing.T) {
	names, err := fs.Glob(migrations.FS, "*exposure_grant_expiry*.sql")
	if err != nil || len(names) != 1 || names[0] != "0068_exposure_grant_expiry.sql" {
		t.Fatalf("migration files %v, %v; want 0068_exposure_grant_expiry.sql", names, err)
	}
	b, err := fs.ReadFile(migrations.FS, names[0])
	if err != nil {
		t.Fatal(err)
	}
	up := strings.ToUpper(string(b))
	for _, bad := range []string{"CREATE ROLE", "DROP TABLE", "DISABLE TRIGGER", "ON DELETE CASCADE", "DROP POLICY"} {
		if strings.Contains(up, bad) {
			t.Errorf("the migration holds %q", bad)
		}
	}
}

// A1130: the expiry in one call: the unspent expired grant becomes EXPIRED and the decision's reservation is released with the reason GRANT_EXPIRED; the room is free at once.
func TestTheExpiryOfAnUnspentGrantReleasesTheRoomInOneCall(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	if _, _, err := w.reserveAs("ten_a", unitItems, 200, "dec_3"); err == nil {
		t.Fatal("200 more fits in 1000 with 900 held")
	}
	e, err := w.expire(t, w.trustA, "grt_1", xpExpiry)
	if err != nil {
		t.Fatal(err)
	}
	if e.Decision != "dec_1" || e.Unit == nil || *e.Unit != unitItems || *e.Magnitude != 600 || *e.Used != 300 || *e.Limit != 1000 || !e.GrantExpired || !e.RoomReleased {
		t.Fatalf("the answer %+v", e)
	}
	if s := w.status(t, "grt_1"); s != "EXPIRED" {
		t.Fatalf("the grant is %s", s)
	}
	var reason string
	if err := w.admin.QueryRow(ctx(t), `SELECT reason FROM exposure_release WHERE decision_id = 'dec_1'`).Scan(&reason); err != nil || reason != "GRANT_EXPIRED" {
		t.Fatalf("release reason %q, %v", reason, err)
	}
	if used, _, err := w.reserveAs("ten_a", unitItems, 200, "dec_3"); err != nil || used != 500 {
		t.Fatalf("the freed room: used %d, %v", used, err)
	}
	// a replay moves nothing and answers the meter
	again, err := w.expire(t, w.trustA, "grt_1", xpExpiry.Add(time.Hour))
	if err != nil || again.GrantExpired || again.RoomReleased || *again.Used != 500 {
		t.Fatalf("replay %+v, %v", again, err)
	}
}

// REQ-EXE-001, INV-17: only a grant that was never spent and is ISSUED and has reached its expiry can be expired; the refusals are 23X09 for a grant that is not expirable and 23X08 for none of the
// tenant's.
func TestTheExpiryRefusesAGrantThatIsSpentNotYetExpiredOrUnknown(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	_, err := w.expire(t, w.trustA, "grt_1", xpExpiry.Add(-time.Millisecond))
	wantSQLState(t, err, "23X09") // a millisecond early
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_1', 1, now() FROM decision_grant WHERE grant_id = 'grt_2'`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = 'grt_2'`); err != nil {
		t.Fatal(err)
	}
	_, err = w.expire(t, w.trustA, "grt_2", xpExpiry.Add(time.Hour))
	wantSQLState(t, err, "23X09") // spent
	_, err = w.expire(t, w.trustA, "grt_nope", xpExpiry.Add(time.Hour))
	wantSQLState(t, err, "23X08")
	_, err = w.expire(t, w.trustB, "grt_1", xpExpiry.Add(time.Hour))
	wantSQLState(t, err, "23X08") // another tenant's grant
	_, err = w.expire(t, w.trustA, "grt_1", time.Time{})
	wantSQLState(t, err, "23X09") // a time before the expiry never expires a grant
	if s := w.status(t, "grt_1"); s != "ISSUED" {
		t.Fatalf("grt_1 is %s after the refusals", s)
	}
	if n := countRows(t, w.admin, "exposure_release"); n != 0 {
		t.Fatalf("%d release rows after the refusals", n)
	}
	// a spend row whose status was never moved (the two are written by one transaction in production; the function does not rely on that): the grant was spent, so it is not expired
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_2', 1, now() FROM decision_grant WHERE grant_id = 'grt_1'`); err != nil {
		t.Fatal(err)
	}
	_, err = w.expire(t, w.trustA, "grt_1", xpExpiry.Add(time.Hour))
	wantSQLState(t, err, "23X09")
	if s := w.status(t, "grt_1"); s != "ISSUED" {
		t.Fatalf("grt_1 is %s after the refusal for its spend row", s)
	}
}

// A1130, the guard: the expiry is the meter's READ COMMITTED function and for one tenant's login; any other isolation, and a session with no tenant, are refused.
func TestTheExpiryNeedsAReadCommittedTransactionAndATenantLogin(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	tx, err := w.trustA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx(t), `SELECT * FROM exposure_release_expired_grant('grt_1', $1)`, xpExpiry)
	_ = tx.Rollback(ctx(t))
	wantSQLState(t, err, "25000")
	_, err = w.admin.Exec(ctx(t), `SELECT * FROM exposure_release_expired_grant('grt_1', $1)`, xpExpiry)
	wantState(t, err, "42")
}

// A1130, "no role can do it any other way": the grant's status moves to EXPIRED through the function and nowhere else. Trust, Outcome, the orchestrator and Evidence hold no UPDATE on the table and the
// function is executable by Trust alone; the release row with the new reason cannot be written by any role, and exposure_release itself still refuses it. (Execution keeps the right it always had to
// move a grant's status; that right gives no room back, because only this function releases for GRANT_EXPIRED.)
func TestOnlyTheExpiryFunctionMovesAGrantToExpiredAndReleasesItsRoom(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	for name, pool := range map[string]*pgxpool.Pool{"trust_rw": w.trustA, "outcome_rw": w.outcome, "orchestrator_rw": w.orch, "evidence_rw": w.evid} {
		_, err := pool.Exec(ctx(t), `UPDATE decision_grant SET status = 'EXPIRED' WHERE grant_id = 'grt_1'`)
		if err == nil {
			t.Errorf("%s moved a grant to EXPIRED", name)
		}
		wantState(t, err, "42") // permission denied
	}
	for name, pool := range map[string]*pgxpool.Pool{"execution_rw": w.execA, "outcome_rw": w.outcome, "orchestrator_rw": w.orch, "evidence_rw": w.evid} {
		_, err := pool.Exec(ctx(t), `SELECT * FROM exposure_release_expired_grant('grt_1', $1)`, xpExpiry)
		if err == nil {
			t.Errorf("%s ran the expiry function", name)
		}
	}
	for _, q := range []string{
		`INSERT INTO exposure_release (tenant_id, decision_id, reason) VALUES ('ten_a', 'dec_1', 'GRANT_EXPIRED')`,
		`INSERT INTO exposure_release (tenant_id, decision_id, reason) VALUES ('ten_a', 'dec_1', 'GRANT_VOIDED')`,
		`UPDATE exposure_release SET reason = 'GRANT_EXPIRED'`,
		`DELETE FROM exposure_release`,
	} {
		if _, err := w.trustA.Exec(ctx(t), q); err == nil {
			t.Errorf("trust_rw ran %q", q)
		}
	}
	for _, reason := range []string{"GRANT_EXPIRED", "GRANT_VOIDED"} {
		if _, _, err := w.release("dec_1", reason); err == nil {
			t.Fatalf("exposure_release accepted %s: only the expiry function may release for it", reason)
		} else {
			wantSQLState(t, err, "23514")
		}
	}
	if s := w.status(t, "grt_1"); s != "ISSUED" {
		t.Fatalf("the grant is %s after every refused attempt", s)
	}
	// the table's own check admits the new reason beside the two it had, and no other
	var def string
	if err := w.admin.QueryRow(ctx(t), `SELECT string_agg(pg_get_constraintdef(oid), ' ') FROM pg_constraint WHERE conrelid = 'public.exposure_release'::regclass AND contype = 'c'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"GRANT_EXPIRED", "GRANT_VOIDED", "WATCH_CLOSED", "REMEDY_UNDONE"} {
		if !strings.Contains(def, r) {
			t.Errorf("the reason check %q does not admit %s", def, r)
		}
	}
	if strings.Count(def, "'") != 8 {
		t.Errorf("the reason check %q admits more than the four reasons", def)
	}
}

// The room of a decision whose grant expired is released once, at the meter, whichever of the expiry and the watch closes first: a later WATCH_CLOSED is a conflict, never a second release.
func TestARoomReleasedByTheExpiryIsNotReleasedAgainForAnotherReason(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	if _, err := w.expire(t, w.trustA, "grt_1", xpExpiry); err != nil {
		t.Fatal(err)
	}
	_, _, err := w.release("dec_1", "WATCH_CLOSED")
	wantSQLState(t, err, "23505")
	if n := countRows(t, w.admin, "exposure_release"); n != 1 {
		t.Fatalf("%d release rows, want 1", n)
	}
}

// A1134: a real effect is recorded in full even when it takes the meter past its cap: no envelope check on the excess. The meter then refuses a new reservation with the existing 23X01.
func TestAnExcessIsRecordedPastTheCapAndTheMeterRefusesNewReservations(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t) // 900 of 1000
	var used, limit, excess int64
	rec := func(decision, incident string, realised int64) error {
		return w.trustA.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude, excess_magnitude FROM exposure_record_realised($1, $2, $3, $4)`, decision, incident, unitItems, realised).Scan(&used, &limit, &excess)
	}
	if err := rec("dec_1", "inc_01", 750); err != nil { // 150 over the 600 reserved
		t.Fatal(err)
	}
	if excess != 150 || used != 1050 || limit != 1000 {
		t.Fatalf("excess %d, used %d of %d; want 150, 1050 of 1000 (past the cap)", excess, used, limit)
	}
	if u, l, err := w.read("ten_a", unitItems); err != nil || u != 1050 || l != 1000 {
		t.Fatalf("exposure_read: %d of %d, %v", u, l, err)
	}
	_, _, err := w.reserveAs("ten_a", unitItems, 1, "dec_9")
	wantSQLState(t, err, "23X01")
	// a replay of the same incident counts once and answers the same
	if err := rec("dec_1", "inc_01", 750); err != nil || excess != 150 || used != 1050 {
		t.Fatalf("replay: excess %d used %d, %v", excess, used, err)
	}
	if n := countRows(t, w.admin, "exposure_excess"); n != 1 {
		t.Fatalf("%d excess rows, want 1", n)
	}
	// the arithmetic of used: a release of enough room admits the next one
	if _, _, err := w.release("dec_2", "WATCH_CLOSED"); err != nil {
		t.Fatal(err)
	}
	if u, _, err := w.read("ten_a", unitItems); err != nil || u != 750 {
		t.Fatalf("after the release: %d, %v; want 750", u, err)
	}
	if u, _, err := w.reserveAs("ten_a", unitItems, 250, "dec_9"); err != nil || u != 1000 {
		t.Fatalf("250 on 750 of 1000: %d, %v", u, err)
	}
}

// A1134: a released reservation's realised effect is recorded in full; one below its reservation records no excess; the same incident named for another decision is a conflict (23505).
func TestTheExcessOfAReleasedReservationIsTheWholeRealisedMagnitude(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	if _, _, err := w.release("dec_2", "WATCH_CLOSED"); err != nil {
		t.Fatal(err)
	}
	var used, limit, excess int64
	rec := func(decision, incident string, realised int64) error {
		return w.trustA.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude, excess_magnitude FROM exposure_record_realised($1, $2, $3, $4)`, decision, incident, unitItems, realised).Scan(&used, &limit, &excess)
	}
	if err := rec("dec_2", "inc_02", 40); err != nil || excess != 40 || used != 640 {
		t.Fatalf("released reservation: excess %d used %d, %v; want 40, 640", excess, used, err)
	}
	if err := rec("dec_1", "inc_03", 500); err != nil || excess != 0 || used != 640 {
		t.Fatalf("below the reservation: excess %d used %d, %v; want 0, 640", excess, used, err)
	}
	if n := countRows(t, w.admin, "exposure_excess"); n != 1 {
		t.Fatalf("%d excess rows, want 1", n)
	}
	if n := countRows(t, w.admin, "exposure_late_success"); n != 1 {
		t.Fatalf("%d late-success rows, want 1 (dec_1 is held late)", n)
	}
	// a second incident of a decision already held late is not covered by its reservation again: the whole realised magnitude is excess
	if err := rec("dec_1", "inc_06", 50); err != nil || excess != 50 || used != 690 {
		t.Fatalf("second incident of a held decision: excess %d used %d, %v; want 50, 690", excess, used, err)
	}
	wantSQLState(t, rec("dec_1", "inc_02", 40), "23505")
	wantSQLState(t, rec("dec_1", "inc_04", 0), "23514")
	if _, _, err := w.release("dec_1", "WATCH_CLOSED"); err == nil {
		t.Fatal("a reservation held late was released for WATCH_CLOSED")
	} else {
		wantSQLState(t, err, "23X04")
	}
	// no envelope in the unit: an error, not a silent drop
	_, err := w.trustA.Exec(ctx(t), `SELECT * FROM exposure_record_realised('dec_1', 'inc_05', 'tst.unit.hours', 5)`)
	wantSQLState(t, err, "23X02")
}

// The excess table is Trust's own, insert-only, tenant-scoped: row security forced, one row policy for the reader, no privilege for any power role but SELECT for Trust, no cascade, the immutability
// triggers of every other exposure table, named indexes. The function that writes it is executable by Trust alone.
func TestTheExcessTableIsInsertOnlyTenantScopedAndTrustsOwn(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	if err := w.trustA.QueryRow(ctx(t), `SELECT 1 FROM exposure_record_realised('dec_1', 'inc_01', $1, 700)`, unitItems).Scan(new(int)); err != nil {
		t.Fatal(err)
	}
	var forced, rls bool
	if err := w.admin.QueryRow(ctx(t), `SELECT relforcerowsecurity, relrowsecurity FROM pg_class WHERE oid = 'public.exposure_excess'::regclass`).Scan(&forced, &rls); err != nil || !forced || !rls {
		t.Fatalf("row security forced %v enabled %v, %v", forced, rls, err)
	}
	for _, q := range []string{`UPDATE exposure_excess SET magnitude = 1`, `DELETE FROM exposure_excess`, `TRUNCATE exposure_excess`, `INSERT INTO exposure_excess (tenant_id, incident_id, decision_id, unit, magnitude) VALUES ('ten_a', 'inc_x', 'dec_1', 'tst.unit.items', 1)`} {
		for name, pool := range map[string]*pgxpool.Pool{"trust_rw": w.trustA, "execution_rw": w.execA, "outcome_rw": w.outcome, "admin": w.admin} {
			if name == "admin" && strings.HasPrefix(q, "INSERT") {
				continue // the test's admin is the superuser: row security does not bind it; the privilege is the power roles' question
			}
			if _, err := pool.Exec(ctx(t), q); err == nil {
				t.Errorf("%s ran %q", name, q)
			}
		}
	}
	for name, pool := range map[string]*pgxpool.Pool{"execution_rw": w.execA, "outcome_rw": w.outcome, "orchestrator_rw": w.orch, "evidence_rw": w.evid} {
		if _, err := pool.Exec(ctx(t), `SELECT * FROM exposure_record_realised('dec_1', 'inc_77', $1, 5)`, unitItems); err == nil {
			t.Errorf("%s ran exposure_record_realised", name)
		}
		if _, err := pool.Exec(ctx(t), `SELECT * FROM exposure_excess`); err == nil {
			t.Errorf("%s read exposure_excess", name)
		}
	}
	var n int
	if err := w.trustA.QueryRow(ctx(t), `SELECT count(*) FROM exposure_excess`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("trust_rw reads %d rows, %v; want its own 1", n, err)
	}
	if err := w.trustB.QueryRow(ctx(t), `SELECT count(*) FROM exposure_excess`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tenant B's trust_rw reads %d rows, %v; want 0", n, err)
	}
	var idx int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_indexes WHERE tablename = 'exposure_excess' AND indexname IN ('exposure_excess_pkey', 'exposure_excess_meter_idx', 'exposure_excess_decision_idx')`).Scan(&idx); err != nil || idx != 3 {
		t.Fatalf("%d of the 3 named indexes exist, %v", idx, err)
	}
	var cascade int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_constraint WHERE conrelid = 'public.exposure_excess'::regclass AND contype = 'f' AND confdeltype = 'c'`).Scan(&cascade); err != nil || cascade != 0 {
		t.Fatalf("%d cascading foreign keys, %v", cascade, err)
	}
	var triggers int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_trigger WHERE tgrelid = 'public.exposure_excess'::regclass AND NOT tgisinternal`).Scan(&triggers); err != nil || triggers < 2 {
		t.Fatalf("%d triggers, %v; want the immutability and truncate guards", triggers, err)
	}
}

// A1182: the room of a grant that Execution voided is released with its own reason, GRANT_VOIDED, never GRANT_EXPIRED: a void is not an expiry, and the Record must say which one gave the room back. The
// grant's status stays VOID (final, 0014); only the room moves.
func TestTheRoomOfAVoidGrantIsReleasedWithTheReasonGrantVoided(t *testing.T) {
	w := newXpWorld(t)
	w.metered(t)
	if _, err := w.execA.Exec(ctx(t), `UPDATE decision_grant SET status = 'VOID' WHERE grant_id = 'grt_1'`); err != nil {
		t.Fatal(err)
	}
	e, err := w.expire(t, w.trustA, "grt_1", xpExpiry.Add(-time.Hour)) // a void grant needs no expiry to have passed
	if err != nil {
		t.Fatal(err)
	}
	if e.GrantExpired || !e.RoomReleased {
		t.Fatalf("the answer %+v: the grant was not moved (it is VOID already) and the room is released", e)
	}
	if s := w.status(t, "grt_1"); s != "VOID" {
		t.Fatalf("the grant is %s, want VOID", s)
	}
	var reason string
	if err := w.admin.QueryRow(ctx(t), `SELECT reason FROM exposure_release WHERE decision_id = 'dec_1'`).Scan(&reason); err != nil || reason != "GRANT_VOIDED" {
		t.Fatalf("release reason %q, %v; want GRANT_VOIDED", reason, err)
	}
}
