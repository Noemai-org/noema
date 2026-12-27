package db_test

// TRU-14, A2156 (Interim; migration 0226; REQ-TRU-001, REQ-AUD-001, REQ-SEC-004; INV-12, AGENT-16): the enterprise's limit of the refusals of one principal that have an event of their own, and the period it is
// counted in. With no limit, or half of one, every refusal is written. Real PostgreSQL, one login for each tenant and power. The tests age a window instead of waiting for it. All data is SYNTHETIC.

import (
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

const rlUser = "usr_synth0001"

const tsq = `'2026-12-01T12:00:00Z'::timestamptz` // SYNTHETIC

// rlEpoch is the world's SYNTHETIC clock at the start: the functions take their time from the caller (the process's clock), never from the database's, so a test advances it and touches no row (INV-21).
var rlEpoch = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type rlWorld struct {
	*cfWorld
	console *pgxpool.Pool // ten_a's control-plane admin login
	at      time.Time     // the caller's clock
}

func newRlWorld(t *testing.T) *rlWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	return &rlWorld{cfWorld: &cfWorld{admin: admin, trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a"), trustB: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_b"),
		execA: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")}, console: testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin"), at: rlEpoch}
}

func (w *rlWorld) set(t *testing.T, limit, seconds any) {
	t.Helper()
	if _, err := w.console.Exec(ctx(t), `SELECT refusal_limit_set_t($1, $2, $3)`, limit, seconds, w.at); err != nil {
		t.Fatal(err)
	}
	w.at = w.at.Add(time.Millisecond) // the refusals that follow are after the setting, as they are when the clock runs
}

type rlAnswer struct {
	known, write bool
	rest         *int64
	from, to     *time.Time
}

func (w *rlWorld) refuse(t *testing.T, pool *pgxpool.Pool, principal string) rlAnswer {
	t.Helper()
	var a rlAnswer
	if err := pool.QueryRow(ctx(t), `SELECT * FROM refusal_count_t($1, 'recev_SYNTHNONE', $2)`, principal, w.at).Scan(&a.known, &a.write, &a.rest, &a.from, &a.to); err != nil {
		t.Fatal(err)
	}
	return a
}

// writes is which of n refusals of the principal have an event of their own.
func (w *rlWorld) writes(t *testing.T, pool *pgxpool.Pool, principal string, n int) string {
	t.Helper()
	out := ""
	for range n {
		a := w.refuse(t, pool, principal)
		if a.known {
			t.Fatal("known, and there is no such event")
		}
		out += map[bool]string{true: "W", false: "c"}[a.write]
		if a.rest != nil {
			out += fmt.Sprintf("(%d)", *a.rest)
		}
	}
	return out
}

// age moves the caller's clock on by d. No row is touched: a period ends by the time the caller gives.
func (w *rlWorld) age(t *testing.T, d time.Duration) {
	t.Helper()
	w.at = w.at.Add(d)
}

func (w *rlWorld) windows(t *testing.T) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM refusal_window`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestA2156WithNoLimitOrHalfOfOneEveryRefusalIsWrittenAndNothingIsCounted(t *testing.T) {
	w := newRlWorld(t)
	for _, c := range []struct {
		name           string
		limit, seconds any
		set            bool
	}{{name: "never set"}, {"no period", 1, nil, true}, {"no limit", nil, 60, true}, {"both taken away", nil, nil, true}} {
		if c.set {
			w.set(t, c.limit, c.seconds)
		}
		if got := w.writes(t, w.trustA, rlUser, 4); got != "WWWW" || w.windows(t) != 0 {
			t.Errorf("%s: %s with %d windows; want every refusal written and no window", c.name, got, w.windows(t))
		}
	}
	var settings int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM refusal_limit_setting WHERE config_version > 3`).Scan(&settings); err != nil || settings != 0 {
		t.Errorf("%d settings nobody made (%v)", settings, err)
	}
}

func TestA2156TheLimitIsForEachPrincipalOfEachTenantAndTheNextRefusalAfterThePeriodGivesTheRest(t *testing.T) {
	w := newRlWorld(t)
	w.set(t, 2, 60)
	for _, c := range []struct {
		pool      *pgxpool.Pool
		principal string
		want      string
	}{{w.trustA, rlUser, "WWccc"}, {w.trustA, "usr_synth0002", "WWc"}, {w.trustB, rlUser, "WWWW"}} { // ten_b has set nothing
		if got := w.writes(t, c.pool, c.principal, len(c.want)); got != c.want {
			t.Errorf("%s: %s, want %s", c.principal, got, c.want)
		}
	}
	w.age(t, 59*time.Second)
	if got := w.writes(t, w.trustA, rlUser, 1); got != "c" {
		t.Errorf("a second before the end: %s", got)
	}
	w.age(t, time.Second)
	a := w.refuse(t, w.trustA, rlUser)
	if !a.write || a.rest == nil || *a.rest != 4 || a.to.Sub(*a.from) != time.Minute {
		t.Fatalf("after the period: %+v; want the refusal written and 4 for the summary, from the start of the period to its end", a)
	}
	if got := w.writes(t, w.trustA, rlUser, 2); got != "Wc" {
		t.Errorf("the new period: %s", got)
	}
}

func TestA2156ASettingThatChangesEndsTheOpenPeriodUnderTheLimitItStartedWith(t *testing.T) {
	w := newRlWorld(t)
	w.set(t, 1, 3600)
	if got := w.writes(t, w.trustA, rlUser, 4); got != "Wccc" {
		t.Fatal(got)
	}
	w.set(t, 3, 3600)
	if got := w.writes(t, w.trustA, rlUser, 4); got != "W(3)WWc" {
		t.Errorf("%s: want the 3 of the first limit, then the new limit", got)
	}
	w.set(t, nil, nil)
	if got := w.writes(t, w.trustA, rlUser, 2); got != "W(1)W" || w.windows(t) != 0 {
		t.Errorf("%s with %d windows: want the rest, then no limit", got, w.windows(t))
	}
}

func TestA2156TheSweepClosesOnlyThePeriodsOfItsTenantThatHaveEnded(t *testing.T) {
	w := newRlWorld(t)
	w.set(t, 1, 60)
	w.writes(t, w.trustA, rlUser, 3)
	w.writes(t, w.trustA, "usr_synth0002", 1)
	closed := func(pool *pgxpool.Pool) string {
		var principal string
		var rest int64
		var from, to time.Time
		if err := pool.QueryRow(ctx(t), `SELECT * FROM refusal_window_close_t($1)`, w.at).Scan(&principal, &rest, &from, &to); err != nil {
			return "none"
		}
		return fmt.Sprintf("%s:%d:%s", principal, rest, to.Sub(from))
	}
	if got := closed(w.trustA); got != "none" {
		t.Errorf("an open period was closed: %s", got)
	}
	w.age(t, time.Minute)
	if got := closed(w.trustB); got != "none" {
		t.Errorf("another tenant closed %s", got)
	}
	if a, b, c := closed(w.trustA), closed(w.trustA), closed(w.trustA); a != rlUser+":2:1m0s" || b != "usr_synth0002:0:1m0s" || c != "none" {
		t.Errorf("closed %s, %s, %s", a, b, c)
	}
}

// A period whose setting is not there has no limit and no end. It cannot happen while the settings are insert-only; if it does, the count and the sweep refuse and say so, and the period is not left open
// without a word (EL's finding on noema#1846).
func TestA2156APeriodWithNoSettingIsRefused(t *testing.T) {
	w := newRlWorld(t)
	w.set(t, 2, 60)
	w.writes(t, w.trustA, rlUser, 1)
	for _, q := range []string{`ALTER TABLE refusal_limit_setting DISABLE TRIGGER USER`, `DELETE FROM refusal_limit_setting`} {
		if _, err := w.admin.Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	for name, q := range map[string]string{"the count": `SELECT * FROM refusal_count_t('` + rlUser + `', 'recev_SYNTHNONE', ` + tsq + `)`, "the sweep": `SELECT * FROM refusal_window_close_t(` + tsq + `)`} {
		if _, err := w.trustA.Exec(ctx(t), q); err == nil {
			t.Errorf("%s went on with a period that has no setting", name)
		}
	}
}

func TestA2156RefusalsAtOnceAreCountedOneAfterTheOther(t *testing.T) {
	w := newRlWorld(t)
	w.set(t, 5, 3600)
	const n = 24
	var wg sync.WaitGroup
	got := make([]rlAnswer, n)
	for i := range n {
		wg.Add(1)
		go func() { defer wg.Done(); got[i] = w.refuse(t, w.trustA, rlUser) }()
	}
	wg.Wait()
	written := 0
	for _, a := range got {
		if a.write {
			written++
		}
	}
	var count int
	if err := w.admin.QueryRow(ctx(t), `SELECT refused_count FROM refusal_window`).Scan(&count); err != nil || written != 5 || count != n {
		t.Errorf("%d written, %d counted (%v); want 5 and %d", written, count, err, n)
	}
}

func TestA2156TheTablesOfTheLimitHaveTheExactPrivileges(t *testing.T) {
	w := newRlWorld(t)
	assertTableACL(t, w.cfWorld, "refusal_limit_setting", map[string][]string{"record_append": {"SELECT", "INSERT"}})
	assertTableACL(t, w.cfWorld, "refusal_window", map[string][]string{"record_append": {"SELECT", "INSERT", "UPDATE", "DELETE"}})
	assertFunctionACL(t, w.cfWorld, "public.refusal_limit_set_t(integer, integer, timestamp with time zone)", "record_emitter", "record_append")
	assertFunctionACL(t, w.cfWorld, "public.refusal_count_t(text, text, timestamp with time zone)", "trust_rw", "record_append")
	assertFunctionACL(t, w.cfWorld, "public.refusal_window_close_t(timestamp with time zone)", "trust_rw", "record_append")
	assertFunctionACL(t, w.cfWorld, "public.refusal_window_bounds(text, timestamptz)", "record_append")
	w.set(t, 1, 60)
	for _, stmt := range []string{`UPDATE refusal_limit_setting SET max_refusals = 9`, `DELETE FROM refusal_limit_setting`, `TRUNCATE refusal_limit_setting`, `TRUNCATE refusal_window`} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was allowed", stmt)
		}
	}
	for name, c := range map[string]struct {
		pool *pgxpool.Pool
		stmt string
	}{
		"Trust sets a limit": {w.trustA, `SELECT refusal_limit_set_t(9, 9, ` + tsq + `)`}, "Execution counts": {w.execA, `SELECT refusal_count_t('usr_aa', 'recev_aa', ` + tsq + `)`}, "the console counts": {w.console, `SELECT refusal_count_t('usr_aa', 'recev_aa', ` + tsq + `)`},
		"Trust reads the count": {w.trustA, `SELECT * FROM refusal_window`}, "a limit of none": {w.console, `SELECT refusal_limit_set_t(0, 60, ` + tsq + `)`}, "a period of none": {w.console, `SELECT refusal_limit_set_t(1, 0, ` + tsq + `)`},
		"no principal": {w.trustA, `SELECT refusal_count_t(NULL, 'recev_aa', ` + tsq + `)`},
	} {
		if _, err := c.pool.Exec(ctx(t), c.stmt); err == nil {
			t.Errorf("%s: %s was allowed", name, c.stmt)
		}
	}
	var cols string
	if err := w.admin.QueryRow(ctx(t), `SELECT string_agg(attname, ',' ORDER BY attnum) FROM pg_attribute WHERE attrelid = 'refusal_window'::regclass AND attnum > 0`).Scan(&cols); err != nil || cols != "tenant_id,principal_id,window_start,refused_count" {
		t.Errorf("a window holds %s (%v): no reference, no hash and no text", cols, err)
	}
}

// AGENTS section 7, A113, A2151: a database that holds every migration up to 0104 and is given the later ones ends with the catalog of a new database.
func TestA2151ADatabaseAt0104UpgradedEqualsANewOne(t *testing.T) {
	held := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if m := regexp.MustCompile(`^([0-9]{4})_.*\.sql$`).FindStringSubmatch(e.Name()); m != nil {
			if n, _ := strconv.Atoi(m[1]); n <= 104 {
				b, err := fs.ReadFile(migrations.FS, e.Name())
				if err != nil {
					t.Fatal(err)
				}
				held[e.Name()] = &fstest.MapFile{Data: b}
			}
		}
	}
	upgraded, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), upgraded, held); err != nil {
		t.Fatal(err)
	}
	later, err := db.Migrate(ctx(t), upgraded, migrations.FS)
	if err != nil || !strings.Contains(strings.Join(later, ","), "0226_refusal_limit.sql,0227_decision_early_key_kill_switch.sql") {
		t.Fatalf("the upgrade applied %v (%v)", later, err)
	}
	if d := diff(catalog(t, upgraded), catalog(t, migrated(t))); len(d) > 0 {
		t.Errorf("the upgraded database differs:\n%s", strings.Join(d, "\n"))
	}
}

// INV-21, INV-12 (C1 and SR on noema#1846): a period ends by the time the caller gives (the process's clock, which a test or a replay sets), not by the database's. The database's own clock is never read, so
// the same calls at the same given times give the same answers on any day, and no row is rewritten to make a period end.
func TestA2156APeriodEndsByTheTimeTheCallerGivesAndNotByTheDatabasesClock(t *testing.T) {
	w := newRlWorld(t)
	w.set(t, 1, 60)
	start := w.at
	if got := w.writes(t, w.trustA, rlUser, 1); got != "W" {
		t.Fatalf("the first refusal: %s", got)
	}
	w.age(t, 59*time.Second)
	if got := w.writes(t, w.trustA, rlUser, 2); got != "cc" {
		t.Fatalf("two refusals 59 seconds on, inside the period: %s; want both counted", got)
	}
	var before time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT window_start FROM refusal_window`).Scan(&before); err != nil || !before.Equal(start) {
		t.Fatalf("the period starts at %v (%v); want the caller's time %v, not the database's", before, err, start)
	}
	w.age(t, time.Second)
	a := w.refuse(t, w.trustA, rlUser)
	if a.rest == nil || *a.rest != 2 || !a.write || a.to == nil || !a.to.Equal(start.Add(time.Minute)) {
		t.Fatalf("a minute on: %+v; want the period closed with 2 uncounted, ending at the caller's start plus 60 s, and this refusal written", a)
	}
}
