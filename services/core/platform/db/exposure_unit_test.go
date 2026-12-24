package db_test

// PCK-07 neutrality, migration 0063 (ruling A1069 = D3, A1063; Tier 1; REQ-TRU-014, REQ-SEC-004, REQ-AUD-001; INV-14, INV-32, INV-12; AGENT-16): finality and exposure are a bounded magnitude in a
// unit the pack declares. A currency's minor unit is one kind of unit; items, hours and seats are others. The exposure tables carry `unit`; the meter is keyed by (tenant, unit) where it was
// keyed by (tenant, currency); no limit, margin or window changes. These tests connect as real logins against a real PostgreSQL. All data is SYNTHETIC (the pack unit ids are test values).

import (
	"errors"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

const (
	unitItems = "tst.unit.items"
	unitHours = "tst.unit.hours"
)

// A1069, REQ-TRU-014, INV-32: the meter is keyed by (tenant, unit). A unit that is not money has its own envelope and its own sum; a reservation in one unit neither uses nor is refused by
// another's, whether the other is a currency or a pack unit, and the limit is inclusive exactly as it is for money.
func TestTheMeterIsKeyedByTenantAndUnit(t *testing.T) {
	w := newCfWorld(t)
	for _, u := range []struct {
		unit  string
		limit int64
	}{{unitItems, 100}, {unitHours, 40}, {"XTA", 1000}} {
		if err := w.envelope("ten_a", u.unit, u.limit); err != nil {
			t.Fatalf("envelope in %s: %v", u.unit, err)
		}
	}
	if used, limit, err := w.reserveAs("ten_a", unitItems, 60, "dec_1"); err != nil || used != 60 || limit != 100 {
		t.Fatalf("items after 60: used %d limit %d, %v", used, limit, err)
	}
	_, _, err := w.reserveAs("ten_a", unitItems, 41, "dec_2")
	wantSQLState(t, err, "23X01") // one more than fits
	if used, limit, err := w.reserveAs("ten_a", unitItems, 40, "dec_3"); err != nil || used != 100 || limit != 100 {
		t.Fatalf("items exactly at the limit: used %d limit %d, %v", used, limit, err)
	}
	if used, limit, err := w.reserveAs("ten_a", unitHours, 40, "dec_4"); err != nil || used != 40 || limit != 40 {
		t.Fatalf("hours with a full items meter: used %d limit %d, %v", used, limit, err)
	}
	if used, _, err := w.read("ten_a", "XTA"); err != nil || used != 0 {
		t.Fatalf("XTA read beside two full pack units: used %d, %v", used, err)
	}
	_, _, err = w.reserveAs("ten_a", unitItems, 100, "dec_4")
	wantSQLState(t, err, "23505") // a decision reserved in one unit is not replayed in another
	if _, _, err := w.read("ten_b", unitItems); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("ten_b reads ten_a's items envelope: %v; want no row", err)
	}
	_, _, err = w.reserveAs("ten_a", "tst.unit.seats", 1, "dec_5")
	wantSQLState(t, err, "23X02") // no envelope in that unit: an unreadable meter is not eligible
}

// A1069, REQ-TRU-014, M1 to M3: a unit is a three-letter currency code or a pack unit id (money.v2: CurrencyCode, PackUnit); anything else is malformed. The magnitude is still a positive
// integer within 2^53-1.
func TestAUnitHasTheShapeOfACurrencyCodeOrAPackUnit(t *testing.T) {
	w := newCfWorld(t)
	for _, bad := range []string{"items", "ITEMS", "ng", "ngn", "tst.unit.", "tst.unit.Items", "Tst.unit.items", "tst.units.items", "tst.unit.items ", " XTA", ""} {
		wantState(t, w.envelope("ten_a", bad, 10), "23")
		_, _, err := w.reserveAs("ten_a", bad, 1, "dec_x")
		wantSQLState(t, err, "23514")
	}
	if err := w.envelope("ten_a", unitItems, 9007199254740991); err != nil {
		t.Fatalf("a limit at 2^53-1: %v", err)
	}
	wantState(t, w.envelope("ten_a", unitHours, 9007199254740992), "23")
	_, _, err := w.reserveAs("ten_a", unitItems, 9007199254740992, "dec_y")
	wantSQLState(t, err, "23514")
}

// A1069: the `unit` column is NOT NULL on both tables; `currency` stays, readable and legacy: it equals the unit for a currency unit and is NULL for a pack unit (never a second source of truth).
func TestTheUnitColumnIsTheKeyAndTheCurrencyColumnIsLegacy(t *testing.T) {
	w := newCfWorld(t)
	if err := w.envelope("ten_a", "XTA", 100); err != nil {
		t.Fatal(err)
	}
	if err := w.envelope("ten_a", unitItems, 100); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ unit, decision string }{{"XTA", "dec_1"}, {unitItems, "dec_2"}} {
		if _, _, err := w.reserveAs("ten_a", c.unit, 5, c.decision); err != nil {
			t.Fatal(err)
		}
	}
	for _, tbl := range []string{"exposure_envelope", "exposure_entry"} {
		var notNull bool
		if err := w.admin.QueryRow(ctx(t), `SELECT a.attnotnull FROM pg_attribute a WHERE a.attrelid = ('public.' || $1)::regclass AND a.attname = 'unit' AND NOT a.attisdropped`, tbl).Scan(&notNull); err != nil || !notNull {
			t.Errorf("%s.unit: not null %v, %v", tbl, notNull, err)
		}
		var legacy int
		if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM `+tbl+` WHERE currency IS DISTINCT FROM CASE WHEN unit ~ '^[A-Z]{3}$' THEN unit END`).Scan(&legacy); err != nil || legacy != 0 {
			t.Errorf("%s: %d rows whose legacy currency is not the unit of a currency (and NULL otherwise): %v", tbl, legacy, err)
		}
		var comment string
		if err := w.admin.QueryRow(ctx(t), `SELECT coalesce(col_description(('public.' || $1)::regclass, a.attnum), '') FROM pg_attribute a WHERE a.attrelid = ('public.' || $1)::regclass AND a.attname = 'currency'`, tbl).Scan(&comment); err != nil || !strings.Contains(comment, "LEGACY") {
			t.Errorf("%s.currency is not marked legacy: %q, %v", tbl, comment, err)
		}
		if _, err := w.admin.Exec(ctx(t), `UPDATE `+tbl+` SET unit = unit`); err == nil {
			t.Errorf("%s: UPDATE of the unit was allowed (rows are immutable)", tbl)
		}
	}
	// the legacy column can never disagree with the unit
	_, err := w.admin.Exec(ctx(t), `INSERT INTO exposure_entry (tenant_id, decision_id, unit, currency, magnitude) VALUES ('ten_a', 'dec_z', 'XTA', 'USD', 1)`)
	wantSQLState(t, err, "23514")
	_, err = w.admin.Exec(ctx(t), `INSERT INTO exposure_entry (tenant_id, decision_id, unit, magnitude) VALUES ('ten_a', 'dec_z', NULL, 1)`)
	wantSQLState(t, err, "23502")
}

// A1069, A1063: an upgrade loses no data. A database that holds the exposure tables as 0052 and 0061 made them, with rows in them, is migrated by the files after 0062: every row keeps its
// tenant, decision, limit and amount (now `limit_magnitude` and `magnitude`), its `unit` is its old currency, and the meter answers as it did.
func TestTheUnitMigrationKeepsEveryExistingRow(t *testing.T) {
	before := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	number := regexp.MustCompile(`^([0-9]{4})_.*\.sql$`)
	var later []string
	for _, e := range entries {
		m := number.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n <= 62 {
			b, err := fs.ReadFile(migrations.FS, e.Name())
			if err != nil {
				t.Fatal(err)
			}
			before[e.Name()] = &fstest.MapFile{Data: b}
		} else {
			later = append(later, e.Name())
		}
	}
	if len(later) == 0 {
		t.Fatal("no migration numbered 0063 or above: the unit migration is missing")
	}
	pool, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), pool, before); err != nil {
		t.Fatalf("migrate to 0062: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`,
		`SELECT provision_exposure_envelope('ten_a', 'XTA', 1000)`,
		`SELECT provision_exposure_envelope('ten_a', 'USD', 500)`,
		`SELECT provision_exposure_envelope('ten_b', 'XTA', 70)`,
		`INSERT INTO exposure_entry (tenant_id, decision_id, currency, amount_minor) VALUES ('ten_a', 'dec_1', 'XTA', 300), ('ten_a', 'dec_2', 'USD', 20), ('ten_b', 'dec_1', 'XTA', 7)`,
		`INSERT INTO exposure_release (tenant_id, decision_id, reason) VALUES ('ten_a', 'dec_2', 'WATCH_CLOSED')`,
		`INSERT INTO exposure_late_success (tenant_id, decision_id) VALUES ('ten_a', 'dec_1')`,
	} {
		if _, err := pool.Exec(ctx(t), q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	applied, err := db.Migrate(ctx(t), pool, migrations.FS)
	if err != nil || strings.Join(applied, ",") != strings.Join(later, ",") {
		t.Fatalf("the upgrade applied %v (%v), want %v", applied, err, later)
	}
	type env struct {
		tenant, unit string
		limit        int64
	}
	var envs []env
	rows, err := pool.Query(ctx(t), `SELECT tenant_id, unit, limit_magnitude FROM exposure_envelope ORDER BY tenant_id, unit`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var e env
		if err := rows.Scan(&e.tenant, &e.unit, &e.limit); err != nil {
			t.Fatal(err)
		}
		envs = append(envs, e)
	}
	rows.Close()
	want := []env{{"ten_a", "USD", 500}, {"ten_a", "XTA", 1000}, {"ten_b", "XTA", 70}} // ORDER BY tenant_id, unit: USD sorts before XTA
	if len(envs) != len(want) {
		t.Fatalf("envelopes %v, want %v", envs, want)
	}
	for i := range want {
		if envs[i] != want[i] {
			t.Fatalf("envelope %d: %v, want %v", i, envs[i], want[i])
		}
	}
	var n int
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM exposure_entry WHERE (tenant_id, decision_id, unit, currency, magnitude) IN
		(('ten_a', 'dec_1', 'XTA', 'XTA', 300), ('ten_a', 'dec_2', 'USD', 'USD', 20), ('ten_b', 'dec_1', 'XTA', 'XTA', 7))`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("%d of 3 entries kept with their unit, legacy currency and magnitude: %v", n, err)
	}
	if err := pool.QueryRow(ctx(t), `SELECT (SELECT count(*) FROM exposure_release) + (SELECT count(*) FROM exposure_late_success)`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("%d release and late-success rows kept, want 2: %v", n, err)
	}
}

// A1063 (the emitter allow-list), REQ-AUD-008, INV-11, INV-14: 0056 (A902, A928) moved the emitter allow-lists out of the function bodies of 0011 and 0046 into `emitter_registry` and seeded
// no target name ("a target never writes into Noema's Record", A876). The live schema, every migration applied in order, names no `mock-` identity: in no function body of the two schemas the
// migrations own, no registry row and no constraint. This is a characterisation of what 0056 did, so it passes before and after 0063; it fails if a later migration restores a list.
func TestNoLiveEmitterAllowListNamesATarget(t *testing.T) {
	pool, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	var bodies []string
	rows, err := pool.Query(ctx(t), `SELECT n.nspname || '.' || p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname IN ('public', 'noema_sig') AND p.prokind = 'f' AND pg_get_functiondef(p.oid) ~ 'mock-'
		  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, s)
	}
	rows.Close()
	if len(bodies) > 0 {
		t.Errorf("function bodies that name a target (an allow-list that 0056 should have replaced): %v", bodies)
	}
	var n int
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM emitter_registry WHERE emitter ~ '^mock'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d emitter_registry rows name a target: %v", n, err)
	}
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM tenant_login WHERE emitter ~ '^mock'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d logins are bound to a target name: %v", n, err)
	}
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM pg_constraint k WHERE pg_get_constraintdef(k.oid) ~ 'mock-'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d constraints list a target name: %v", n, err)
	}
}
