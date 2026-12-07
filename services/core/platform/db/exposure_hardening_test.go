package db_test

// A1010 (Architect, 7 Dec 2026), TRU-17 follow-up to noema#1184: C2's read of migration 0052 (P2 1 to 8) and SR's, as tests. P2 1 (a replay of a released reservation) is in exposure_release_test.go.
// REQ-TRU-014, REQ-SEC-004, REQ-AUD-001; INV-21, INV-31, INV-32, INV-12. These tests connect as real logins against a real PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// P2 2: the no-overrun guarantee holds in READ COMMITTED only (the advisory lock is taken after a REPEATABLE READ caller's snapshot may exist, so two reservations both read the old sum). The
// three writing functions refuse any other isolation level, before they read or write anything.
func TestTheMeterFunctionsRefuseAnyIsolationLevelButReadCommitted(t *testing.T) {
	w := meterWithTwo(t)
	for _, level := range []pgx.TxIsoLevel{pgx.RepeatableRead, pgx.Serializable} {
		for _, call := range []struct{ name, sql string }{
			{"exposure_reserve", `SELECT * FROM exposure_reserve('NGN', 10, 'dec_1')`},
			{"exposure_release", `SELECT * FROM exposure_release('dec_2', 'WATCH_CLOSED')`},
			{"exposure_record_late", `SELECT * FROM exposure_record_late('dec_2')`},
		} {
			tx, err := w.trustA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: level})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx(t), `SELECT 1`); err != nil { // the snapshot exists before the call, as in the scenario
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx(t), call.sql)
			_ = tx.Rollback(ctx(t))
			t.Run(string(level)+" "+call.name, func(t *testing.T) { wantSQLState(t, err, "25000") })
		}
	}
	if n := countRows(t, w.admin, "exposure_release"); n != 0 {
		t.Fatalf("%d releases after the refusals", n)
	}
	// READ COMMITTED, the default and the explicit level, works.
	tx, err := w.trustA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `SELECT * FROM exposure_release('dec_2', 'WATCH_CLOSED')`); err != nil {
		t.Fatalf("READ COMMITTED: %v", err)
	}
}

// P2 8: a reservation is tied to the tenant's own ALLOW decision. A Trust bug or a Trust login cannot fill the envelope with decision ids that were never allowed, and a decision of another
// tenant, a REJECT and an ESCALATE reserve nothing.
func TestAReservationRestsOnTheTenantsOwnAllowDecision(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	w.decide("ten_a", "dec_reject", "REJECT")
	w.decide("ten_a", "dec_escalate", "ESCALATE")
	w.allow("ten_b", "dec_theirs") // another tenant's ALLOW
	for _, id := range []string{"dec_none", "dec_reject", "dec_escalate", "dec_theirs"} {
		_, _, err := w.reserveRaw("ten_a", "NGN", 10, id)
		t.Run(id, func(t *testing.T) { wantSQLState(t, err, "23X07") })
	}
	if n := countRows(t, w.admin, "exposure_entry"); n != 0 {
		t.Fatalf("%d entries after the refusals", n)
	}
	w.allow("ten_a", "dec_ok")
	if used, _, err := w.reserveRaw("ten_a", "NGN", 10, "dec_ok"); err != nil || used != 10 {
		t.Fatalf("an ALLOW decision of the tenant: used %d, %v", used, err)
	}
	// a replay of a reservation that exists still answers the meter (INV-21); the decision is the one it was
	if used, _, err := w.reserveRaw("ten_a", "NGN", 10, "dec_ok"); err != nil || used != 10 {
		t.Fatalf("a replay: used %d, %v", used, err)
	}
}

// Nit (C2): the decision id is bounded at 128 characters in all three functions, so a very long id is a refusal with a reason and not an index-row error (54000) by accident.
func TestADecisionIdIsAtMost128Characters(t *testing.T) {
	w := meterWithTwo(t)
	long := strings.Repeat("d", 129)
	ok := strings.Repeat("e", 128)
	w.allow("ten_a", long)
	w.allow("ten_a", ok)
	_, _, err := w.reserveRaw("ten_a", "NGN", 1, long)
	wantSQLState(t, err, "23514")
	if _, _, err := w.reserveRaw("ten_a", "NGN", 1, ok); err != nil {
		t.Fatalf("128 characters: %v", err)
	}
	_, _, err = w.release(long, "WATCH_CLOSED")
	wantSQLState(t, err, "23514")
	_, _, err = w.lateSuccess(long)
	wantSQLState(t, err, "23514")
	if _, _, err := w.release(ok, "WATCH_CLOSED"); err != nil {
		t.Fatalf("128 characters: %v", err)
	}
}

// P2 5: every role the database knows, and PUBLIC, holds no EXECUTE on the five functions but the ones the design gives: Trust's login group on the four Trust calls, nobody on provisioning.
func TestOnlyTrustCallsTheMeterAndNobodyButTheOwnerProvisions(t *testing.T) {
	w := newCfWorld(t)
	roles := append(append([]string{}, groupRolesForProvisioning...), "evidence_verify")
	for _, fn := range []struct {
		sig     string
		allowed map[string]bool
	}{
		{"public.exposure_reserve(text, bigint, text)", map[string]bool{"trust_rw": true}},
		{"public.exposure_read(text)", map[string]bool{"trust_rw": true}},
		{"public.exposure_release(text, text)", map[string]bool{"trust_rw": true}},
		{"public.exposure_record_late(text)", map[string]bool{"trust_rw": true}},
		{"public.provision_exposure_envelope(text, text, bigint)", map[string]bool{}},
	} {
		for _, role := range roles {
			var can bool
			if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege($1, $2::regprocedure, 'EXECUTE')`, role, fn.sig).Scan(&can); err != nil {
				t.Fatalf("%s for %s: %v", fn.sig, role, err)
			}
			if can != fn.allowed[role] {
				t.Errorf("%s: EXECUTE for %s is %v, want %v", fn.sig, role, can, fn.allowed[role])
			}
		}
		var public bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('public', $1::regprocedure, 'EXECUTE')`, fn.sig).Scan(&public); err != nil || public {
			t.Errorf("%s is executable by PUBLIC (%v, %v)", fn.sig, public, err)
		}
	}
	// the tables: only Trust's SELECT on the three tenant tables, and nothing on the envelope, for every role and PUBLIC
	for _, tbl := range []string{"exposure_envelope", "exposure_entry", "exposure_release", "exposure_late_success"} {
		for _, role := range append(roles, "public") {
			var write, read bool
			if err := w.admin.QueryRow(ctx(t), `SELECT has_table_privilege($1, $2::regclass, 'INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER'), has_table_privilege($1, $2::regclass, 'SELECT')`,
				role, "public."+tbl).Scan(&write, &read); err != nil {
				t.Fatalf("%s for %s: %v", tbl, role, err)
			}
			wantRead := role == "trust_rw" && tbl != "exposure_envelope"
			if write || read != wantRead {
				t.Errorf("%s for %s: write %v, select %v; want write false, select %v", tbl, role, write, read, wantRead)
			}
		}
	}
}

// exposureLockKey is the advisory lock the three functions take, named here so that a test can hold it from a session of its own.
func exposureLockKey(tenant, currency string) string { return "exposure:" + tenant + ":" + currency }

// holdExposureLock takes the tenant and currency's advisory lock in a session of the test's own and returns the call that gives it back.
func (w *cfWorld) holdExposureLock(t *testing.T, tenant, currency string) (unlock func()) {
	t.Helper()
	conn, err := w.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx(t), `SELECT pg_advisory_lock(hashtextextended($1, 0))`, exposureLockKey(tenant, currency)); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	done := false
	unlock = func() {
		if done {
			return
		}
		done = true
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, exposureLockKey(tenant, currency))
		conn.Release()
	}
	t.Cleanup(unlock)
	return unlock
}

// waitBlockedOnTheLock waits until a statement that calls fn is waiting for an advisory lock. A function that does not take the lock never gets there, and the test fails after the wait.
func (w *cfWorld) waitBlockedOnTheLock(t *testing.T, fn string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND wait_event = 'advisory'
			AND query LIKE '%' || $1 || '%'`, fn+"(").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("%s did not wait for the advisory lock: it does not take it before it reads", fn)
}

func awaitErr(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(30 * time.Second):
		t.Fatal("the call did not return after the lock was given back")
		return nil
	}
}

// P2 3: the locks are proven by two connections. T2 holds the meter's lock; T1 calls the function and must wait; while T1 waits, what the lock protects changes (T2's commit); when the lock is given
// back, T1 decides on what it then reads, not on what it read before it waited. Removing a lock line, or moving the read before it, fails the test.
func TestExposureReserveDecidesOnTheMeterAfterItHasTheLock(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.reserveAs("ten_a", "NGN", 600, "dec_a"); err != nil {
		t.Fatal(err)
	}
	unlock := w.holdExposureLock(t, "ten_a", "NGN")
	res := make(chan error, 1)
	go func() { _, _, err := w.reserveAs("ten_a", "NGN", 500, "dec_b"); res <- err }()
	w.waitBlockedOnTheLock(t, "exposure_reserve")
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO exposure_entry (tenant_id, decision_id, currency, amount_minor) VALUES ('ten_a', 'dec_c', 'NGN', 400)`); err != nil {
		t.Fatal(err)
	}
	unlock()
	wantSQLState(t, awaitErr(t, res), "23X01")
	if used, _, err := w.read("ten_a", "NGN"); err != nil || used != 1000 {
		t.Fatalf("used %d, %v; want 1000, the limit and not past it", used, err)
	}
}

func TestExposureReleaseDecidesAfterItHasTheLock(t *testing.T) {
	w := meterWithTwo(t)
	unlock := w.holdExposureLock(t, "ten_a", "NGN")
	res := make(chan error, 1)
	go func() { _, _, err := w.release("dec_1", "WATCH_CLOSED"); res <- err }()
	w.waitBlockedOnTheLock(t, "exposure_release")
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO exposure_late_success (tenant_id, decision_id) VALUES ('ten_a', 'dec_1')`); err != nil { // the other transaction's commit
		t.Fatal(err)
	}
	unlock()
	wantSQLState(t, awaitErr(t, res), "23X04")
	if n := countRows(t, w.admin, "exposure_release"); n != 0 {
		t.Fatalf("%d releases: room was freed for a reservation with a late success (A893)", n)
	}
}

func TestExposureRecordLateDecidesAfterItHasTheLock(t *testing.T) {
	w := meterWithTwo(t)
	unlock := w.holdExposureLock(t, "ten_a", "NGN")
	res := make(chan error, 1)
	go func() { _, _, err := w.lateSuccess("dec_1"); res <- err }()
	w.waitBlockedOnTheLock(t, "exposure_record_late")
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO exposure_release (tenant_id, decision_id, reason) VALUES ('ten_a', 'dec_1', 'WATCH_CLOSED')`); err != nil {
		t.Fatal(err)
	}
	unlock()
	wantSQLState(t, awaitErr(t, res), "23X05")
	if n := countRows(t, w.admin, "exposure_late_success"); n != 0 {
		t.Fatalf("%d late successes recorded for a reservation that was released (A893)", n)
	}
}
