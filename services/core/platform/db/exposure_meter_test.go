package db_test

// TRU-17 slice 2, migration 0052: the per-tenant exposure meter, read and updated in the database inside the spend transaction (REQ-TRU-014, REQ-SEC-004; INV-31, INV-32, INV-12, AGENT-16).
// The envelope (the limit) is provisioned data, never code and never a parameter of a reservation; the tenant comes from the login, never from an argument. These tests connect as real
// logins against a real PostgreSQL. All data is SYNTHETIC.

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
)

func (w *cfWorld) envelope(tenant, currency string, limit int64) error {
	c, cancel := cfCtx()
	defer cancel()
	_, err := w.admin.Exec(c, `SELECT provision_exposure_envelope($1, $2, $3)`, tenant, currency, limit)
	return err
}

// allow records an ALLOW decision of the tenant, as Trust's recorder does before the spend (A1010, P2 8: a reservation rests on the tenant's own ALLOW decision). Seeded by the superuser; a row
// that exists is left as it is.
func (w *cfWorld) allow(tenant, decision string) {
	w.decide(tenant, decision, "ALLOW")
}

func (w *cfWorld) decide(tenant, decision, outcome string) {
	c, cancel := cfCtx()
	defer cancel()
	if _, err := w.admin.Exec(c, decisionRow(decision, tenant, outcome)+` ON CONFLICT DO NOTHING`); err != nil {
		panic(fmt.Sprintf("seed decision %s of %s: %v", decision, tenant, err))
	}
}

// reserveAs is what Trust calls in the spend transaction: the tenant is the login's own, and the decision is an ALLOW decision of that tenant (seeded here).
func (w *cfWorld) reserveAs(tenantLogin string, currency string, amount int64, decision string) (used, limit int64, err error) {
	w.allow(tenantLogin, decision)
	return w.reserveRaw(tenantLogin, currency, amount, decision)
}

// reserveRaw reserves without seeding a decision: the caller states what the database holds.
func (w *cfWorld) reserveRaw(tenantLogin string, currency string, amount int64, decision string) (used, limit int64, err error) {
	c, cancel := cfCtx()
	defer cancel()
	pool := w.trustA
	if tenantLogin == "ten_b" {
		pool = w.trustB
	}
	err = pool.QueryRow(c, `SELECT used_minor, limit_minor FROM exposure_reserve($1, $2, $3)`, currency, amount, decision).Scan(&used, &limit)
	return
}

func (w *cfWorld) read(tenantLogin, currency string) (used, limit int64, err error) {
	c, cancel := cfCtx()
	defer cancel()
	pool := w.trustA
	if tenantLogin == "ten_b" {
		pool = w.trustB
	}
	err = pool.QueryRow(c, `SELECT used_minor, limit_minor FROM exposure_read($1)`, currency).Scan(&used, &limit)
	return
}

// REQ-TRU-014: Trust reads its own tenant's meter from the database; a reservation adds to it and the next read shows it.
func TestTheMeterIsReadAndUpdatedInTheDatabase(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	if used, limit, err := w.read("ten_a", "NGN"); err != nil || used != 0 || limit != 1000 {
		t.Fatalf("empty meter: used %d limit %d, %v", used, limit, err)
	}
	if used, limit, err := w.reserveAs("ten_a", "NGN", 300, "dec_1"); err != nil || used != 300 || limit != 1000 {
		t.Fatalf("after 300: used %d limit %d, %v", used, limit, err)
	}
	if used, _, err := w.read("ten_a", "NGN"); err != nil || used != 300 {
		t.Fatalf("read back: used %d, %v", used, err)
	}
}

// REQ-TRU-014 acceptance: no remedy pushes the meter beyond its envelope. Exactly the limit is allowed (inclusive); one more minor unit is refused and changes nothing.
func TestNoReservationPushesTheMeterBeyondItsEnvelope(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.reserveAs("ten_a", "NGN", 1000, "dec_1"); err != nil {
		t.Fatalf("exactly the limit: %v", err)
	}
	_, _, err := w.reserveAs("ten_a", "NGN", 1, "dec_2")
	wantSQLState(t, err, "23X01")
	if used, _, _ := w.read("ten_a", "NGN"); used != 1000 {
		t.Fatalf("used %d after a refused reservation", used)
	}
	if n := countRows(t, w.admin, "exposure_entry"); n != 1 {
		t.Fatalf("%d entries, want 1", n)
	}
}

// REQ-TRU-014 failure behaviour: an unreadable or missing meter is not eligible (fail closed): no envelope for the currency, no reservation and no read.
func TestWithoutAnEnvelopeThereIsNoReservationAndNoRead(t *testing.T) {
	w := newCfWorld(t)
	_, _, err := w.reserveAs("ten_a", "NGN", 1, "dec_1")
	wantSQLState(t, err, "23X02")
	if _, _, err := w.read("ten_a", "NGN"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a read with no envelope: %v; want no row", err)
	}
	if err := w.envelope("ten_a", "NGN", 100); err != nil {
		t.Fatal(err)
	}
	_, _, err = w.reserveAs("ten_a", "USD", 1, "dec_2")
	wantSQLState(t, err, "23X02") // another currency has no envelope
}

// REQ-TRU-014, M1 to M3: an amount must be a positive integer within 2^53-1, and the currency a three-letter code; the envelope likewise.
func TestAmountsAndEnvelopesAreBounded(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	for _, amount := range []int64{0, -1, 9007199254740992} {
		_, _, err := w.reserveAs("ten_a", "NGN", amount, "dec_x")
		wantSQLState(t, err, "23514")
	}
	_, _, err := w.reserveAs("ten_a", "ngn", 1, "dec_x")
	wantSQLState(t, err, "23514")
	for _, bad := range []struct {
		cur   string
		limit int64
	}{{"NGN", 0}, {"NGN", -5}, {"NGN", 9007199254740992}, {"ng", 5}, {"", 5}} {
		wantState(t, w.envelope("ten_b", bad.cur, bad.limit), "23")
	}
	wantState(t, w.envelope("ten_zz", "NGN", 5), "23")
	wantState(t, w.envelope("ten_a", "NGN", 2000), "23505") // one envelope per tenant and currency; changing a limit is a decided change, not an update
}

// REQ-TRU-014, INV-21: a replay of the same decision is counted once. The same decision with another amount or currency is refused.
func TestAReplayedDecisionIsCountedOnce(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if used, _, err := w.reserveAs("ten_a", "NGN", 400, "dec_1"); err != nil || used != 400 {
			t.Fatalf("replay %d: used %d, %v", i, used, err)
		}
	}
	_, _, err := w.reserveAs("ten_a", "NGN", 401, "dec_1")
	wantState(t, err, "23")
	if n := countRows(t, w.admin, "exposure_entry"); n != 1 {
		t.Fatalf("%d entries, want 1", n)
	}
}

// REQ-TRU-014 acceptance under contention: many reservations at once never take the meter past the limit, and exactly as many succeed as fit.
func TestConcurrentReservationsNeverExceedTheEnvelope(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 100); err != nil {
		t.Fatal(err)
	}
	var ok, full int64
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := w.reserveAs("ten_a", "NGN", 10, "dec_"+strings.Repeat("c", 1)+string(rune('a'+i)))
			switch {
			case err == nil:
				atomic.AddInt64(&ok, 1)
			default:
				atomic.AddInt64(&full, 1)
			}
		}(i)
	}
	wg.Wait()
	if ok != 10 || full != 20 {
		t.Fatalf("%d succeeded and %d refused, want 10 and 20", ok, full)
	}
	if used, _, _ := w.read("ten_a", "NGN"); used != 100 {
		t.Fatalf("used %d, want 100", used)
	}
}

// REQ-SEC-004, INV-12: the tenant is the login's. Another tenant's login neither reads nor draws on this tenant's envelope, and its own has its own meter.
func TestTheMeterIsPerTenant(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.read("ten_b", "NGN"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("ten_b reads ten_a's envelope: %v; want no row", err)
	}
	_, _, err := w.reserveAs("ten_b", "NGN", 1, "dec_1")
	wantSQLState(t, err, "23X02")
	if err := w.envelope("ten_b", "NGN", 50); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.reserveAs("ten_b", "NGN", 50, "dec_1"); err != nil {
		t.Fatal(err)
	}
	if used, _, _ := w.read("ten_a", "NGN"); used != 0 {
		t.Fatalf("ten_a used %d after ten_b's reservation", used)
	}
}

// REQ-SEC-004, REQ-AUD-001: no runtime login writes an envelope or an entry directly or provisions an envelope; Execution has no privilege; both tables are insert-only for every role.
func TestOnlyTheFunctionsWriteAndNothingIsEdited(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 1000); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.reserveAs("ten_a", "NGN", 10, "dec_1"); err != nil {
		t.Fatal(err)
	}
	c := ctx(t)
	// C2's P2 5 (A1010): each row below is complete (every NOT NULL column, a real envelope), so the only thing that can refuse it is the privilege: 42501 and nothing else.
	_, err := w.trustA.Exec(c, `INSERT INTO exposure_envelope (tenant_id, currency, limit_minor, provisioned_by) VALUES ('ten_a', 'USD', 5, 'x')`)
	wantSQLState(t, err, "42501")
	_, err = w.trustA.Exec(c, `INSERT INTO exposure_entry (tenant_id, decision_id, currency, amount_minor) VALUES ('ten_a', 'dec_9', 'NGN', 5)`)
	wantSQLState(t, err, "42501")
	_, err = w.trustA.Exec(c, `SELECT provision_exposure_envelope('ten_a', 'USD', 5)`)
	wantSQLState(t, err, "42501")
	_, err = w.execA.Exec(c, `SELECT * FROM exposure_reserve('NGN', 1, 'dec_8')`)
	wantSQLState(t, err, "42501")
	if _, err := w.execA.Exec(c, `SELECT 1 FROM exposure_envelope`); err == nil {
		t.Fatal("Execution reads the envelope")
	}
	for _, tbl := range []string{"exposure_envelope", "exposure_entry"} {
		for _, stmt := range []string{`UPDATE ` + tbl + ` SET tenant_id = tenant_id`, `DELETE FROM ` + tbl, `TRUNCATE ` + tbl} {
			if _, err := w.admin.Exec(c, stmt); err == nil {
				t.Errorf("%s was allowed", stmt)
			}
			if _, err := w.trustA.Exec(c, stmt); err == nil {
				t.Errorf("%s was allowed to Trust", stmt)
			}
		}
		if tbl == "exposure_envelope" {
			// A920: a registry like tenant_login. No power role holds any privilege on it; Trust reads through exposure_read() and reserves through exposure_reserve().
			for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_append"} {
				var any bool
				if err := w.admin.QueryRow(c, `SELECT has_table_privilege($1, 'public.exposure_envelope', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')`, role).Scan(&any); err != nil || any {
					t.Errorf("%s holds a privilege on exposure_envelope (%v, %v)", role, any, err)
				}
			}
			continue
		}
		var enabled, forced bool
		if err := w.admin.QueryRow(c, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = ('public.' || $1)::regclass`, tbl).Scan(&enabled, &forced); err != nil || !enabled || !forced {
			t.Errorf("%s: row security enabled=%v forced=%v: %v", tbl, enabled, forced, err)
		}
	}
}

// REQ-TRU-014: the meter is per currency. A reservation in one currency neither uses nor is refused by another's envelope, and a decision reserved in one currency is not replayed in another.
func TestTheMeterIsPerCurrency(t *testing.T) {
	w := newCfWorld(t)
	for _, cur := range []string{"NGN", "USD"} {
		if err := w.envelope("ten_a", cur, 100); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := w.reserveAs("ten_a", "NGN", 100, "dec_1"); err != nil {
		t.Fatal(err)
	}
	if used, limit, err := w.reserveAs("ten_a", "USD", 100, "dec_2"); err != nil || used != 100 || limit != 100 {
		t.Fatalf("USD after a full NGN meter: used %d limit %d, %v", used, limit, err)
	}
	if used, _, err := w.read("ten_a", "USD"); err != nil || used != 100 {
		t.Fatalf("USD read: used %d, %v", used, err)
	}
	_, _, err := w.reserveAs("ten_a", "USD", 100, "dec_1")
	wantSQLState(t, err, "23505")
	if n := countRows(t, w.admin, "exposure_entry"); n != 2 {
		t.Fatalf("%d entries, want 2", n)
	}
}

// REQ-SEC-004, INV-12: a login that is bound to no tenant (the migrating role) reserves nothing, and the provisioning login is recorded from the session, never a parameter. Another tenant's
// login reads none of this tenant's envelope or entries directly.
func TestNoTenantNoReservationAndRowsAreTheTenantsOwn(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "NGN", 100); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.reserveAs("ten_a", "NGN", 10, "dec_1"); err != nil {
		t.Fatal(err)
	}
	c := ctx(t)
	_, err := w.admin.Exec(c, `SELECT * FROM exposure_reserve('NGN', 1, 'dec_2')`)
	wantSQLState(t, err, "42501")
	var caller, by string
	if err := w.admin.QueryRow(c, `SELECT session_user`).Scan(&caller); err != nil {
		t.Fatal(err)
	}
	if err := w.admin.QueryRow(c, `SELECT provisioned_by FROM exposure_envelope WHERE tenant_id = 'ten_a'`).Scan(&by); err != nil || by != caller {
		t.Fatalf("provisioned_by %q, want the calling login %q (%v)", by, caller, err)
	}
	if n := countRows(t, w.trustB, "exposure_entry"); n != 0 {
		t.Errorf("ten_b's login reads %d rows of exposure_entry", n)
	}
	if n := countRows(t, w.trustA, "exposure_entry"); n != 1 {
		t.Errorf("ten_a's login reads %d rows of exposure_entry, want 1", n)
	}
	// the envelope is read through exposure_read() only, and only the login's own tenant's (A920)
	if _, limit, err := w.read("ten_a", "NGN"); err != nil || limit != 100 {
		t.Errorf("ten_a's login reads limit %d (%v), want its own 100", limit, err)
	}
	if _, limit, err := w.read("ten_b", "NGN"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("ten_b's login reads limit %d of ten_a's envelope (%v); want no row", limit, err)
	}
}
