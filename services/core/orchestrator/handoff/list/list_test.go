package list_test

// EXE-18 (REQ-TRU-010, REQ-UI-003, REQ-SEC-004; INV-04, INV-12, AGENT-13, AGENT-21; A1855, A1875, A1879, A1891, A2044, A2048, A2049): what the console reads of a tenant's handoffs, on a real PostgreSQL with
// every migration. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA  = "ten_aa"
	tenantB  = "ten_bb"
	operator = "operator:op_synthetic_1"
	unset    = 0 // the version of a handoff decided when its tenant had no setting
)

var emitters = []string{"admin", "core-trust", "core-execution", "core-outcome", "core-workflows"}

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

type world struct {
	t      *testing.T
	admin  *pgxpool.Pool
	clk    *clock.Manual
	rec    *chain.Appender
	logins map[string]*pgxpool.Pool // "<emitter> <tenant>"
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	w := &world{t: t, admin: admin, clk: clk, logins: map[string]*pgxpool.Pool{}}
	w.rec = &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "handoff-list", nil)}
	for _, tenant := range []string{tenantA, tenantB} {
		w.exec(`INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tenant)
		for _, e := range emitters {
			w.logins[e+" "+tenant] = testpg.EmitterLogin(t, admin, dsn, tenant, e)
		}
	}
	return w
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), q, args...); err != nil {
		w.t.Fatalf("%v\n%s", err, q)
	}
}

func (w *world) tx(p *pgxpool.Pool, f func(pgx.Tx) error) {
	w.t.Helper()
	c := ctx(w.t)
	tx, err := p.Begin(c)
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(c) //nolint:errcheck // a commit makes it a no-op
	if err := f(tx); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(c); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) say(tenant, corr, objectRef string, payload map[string]any) {
	w.t.Helper()
	version, _ := contracts.EventMinor("DECISION_MADE")
	w.tx(w.logins["core-trust "+tenant], func(tx pgx.Tx) error {
		_, err := w.rec.Append(ctx(w.t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-trust", Actor: "core-trust", EventType: "DECISION_MADE", ObjectRef: objectRef, SchemaVersion: version, Payload: payload})
		return err
	})
}

// chosen makes the next version of the tenant's default setting and returns it.
func (w *world) chosen(tenant, label string, expected int64) int64 {
	w.t.Helper()
	r, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":"","expected_version":%d,"destination":"CONSOLE_ONLY","label":%q}`, expected, label)))
	if err != nil {
		w.t.Fatal(err)
	}
	w.tx(w.logins["admin "+tenant], func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: w.rec}).Set(ctx(w.t), tx, tenant, operator, "corr_setting01", r)
		return err
	})
	return expected + 1
}

// escalated is a handoff bound to a version of the default setting, with what more its decision says.
func (w *world) escalated(tenant, suffix string, version int64, mode string, more map[string]any) string {
	w.t.Helper()
	p := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE"}
	if version > unset {
		p["handoff_setting"] = map[string]any{"capability_id": "", "config_version": version}
	}
	if mode != "" {
		p["mode"] = mode
	}
	for k, v := range more {
		p[k] = v
	}
	w.say(tenant, "corr_"+suffix, "dec_"+suffix, p)
	return "hof_" + suffix
}

func (w *world) investigation(tenant, inv, corr string) {
	w.t.Helper()
	w.tx(w.admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx(w.t), `SET LOCAL session_replication_role = replica`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx(w.t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
			VALUES ($1, $2, 'recev_' || substr($2, 5), $3, 'RECEIVED', 0, 'usr_100', 'ops', 'ses_' || repeat('a', 32))`, tenant, inv, corr)
		return err
	})
}

func (w *world) open(tenant, ref string) {
	w.t.Helper()
	w.tx(w.logins["admin "+tenant], func(tx pgx.Tx) error {
		_, _, err := (&openstore.Store{Appender: w.rec}).Open(ctx(w.t), tx, tenant, operator, ref)
		return err
	})
}

// verified stands for Outcome's row. What the row must prove is tested where it is made (0207); here it only stands.
func (w *world) verified(tenant, ref, basis string) time.Time {
	w.t.Helper()
	at := w.clk.Now()
	w.tx(w.admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx(w.t), `ALTER TABLE handoff_verified DISABLE TRIGGER handoff_verified_bound`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx(w.t), `INSERT INTO handoff_verified (tenant_id, handoff_ref, correlation_id, basis, verdict_event_id, verified_at) VALUES ($1, $2, 'corr_x', $3, 'evt_' || $2, $4)`, tenant, ref, basis, at)
		return err
	})
	return at
}

func (w *world) list(tenant string, unopened bool, before int64, size int) list.Page {
	w.t.Helper()
	p, err := list.Read(ctx(w.t), w.logins["admin "+tenant], w.clk, unopened, before, size)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) waiting(tenant string) int {
	w.t.Helper()
	n, err := list.Waiting(ctx(w.t), w.logins["admin "+tenant])
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

// row is the one row of the handoff in the tenant's whole list.
func (w *world) row(tenant, ref string) list.Row {
	w.t.Helper()
	for _, r := range w.list(tenant, false, 0, 100).Rows {
		if r.Ref == ref {
			return r
		}
	}
	w.t.Fatalf("the list has no %s", ref)
	return list.Row{}
}

func TestTheListSaysWhatTheRecordSaysOfAHandoff(t *testing.T) {
	w := newWorld(t)
	v := w.chosen(tenantA, "Night desk (SYNTHETIC)", 0)
	made := w.clk.Now()
	w.escalated(tenantA, "a1", v, "GOVERNED", map[string]any{"handoff": map[string]any{"unresolved": "syn.cap.one", "target_confirmed": false}})
	w.clk.Advance(time.Minute)
	w.investigation(tenantA, "inv_b1", "corr_b1")
	w.escalated(tenantA, "b1", v, "ASSISTED", map[string]any{"reason_codes": []string{"STALE", "OTHER"},
		"handoff": map[string]any{"unresolved": "syn.cap.one", "target_confirmed": true, "target_masked": "syn.item:****8213", "evidence_ref": "ctx_01"}})
	created := w.clk.Now()
	w.clk.Advance(90 * time.Second)
	want := list.Row{Ref: "hof_b1", InvestigationID: "inv_b1", CreatedAt: created, Age: 90 * time.Second, Mode: "ASSISTED", Reason: "STALE", Unresolved: "syn.cap.one", TargetConfirmed: true, TargetMasked: "syn.item:****8213",
		EvidenceRef: "ctx_01", Destination: "CONSOLE_ONLY", Label: "Night desk (SYNTHETIC)", Status: list.WaitingToOpen, ChangedAt: created, Waiting: true}
	p := w.list(tenantA, true, 0, 10)
	if len(p.Rows) != 2 || p.Next != 0 || !p.AsOf.Equal(w.clk.Now()) || !reflect.DeepEqual(p.Rows[0], want) {
		t.Fatalf("%+v\nwant first %+v", p, want)
	}
	if o := p.Rows[1]; o.Ref != "hof_a1" || !o.CreatedAt.Equal(made) || o.Age != 150*time.Second || o.TargetConfirmed || o.TargetMasked != "" || o.Reason != "" || o.EvidenceRef != "" {
		t.Errorf("the older one: %+v; what its decision did not say is empty", o)
	}
}

// The five things a handoff can be, and which of them wait (A2049). The count and the list say the same of each.
func TestWhatAHandoffShowsAndWhetherItWaits(t *testing.T) {
	w := newWorld(t)
	v := w.chosen(tenantA, "Operator console", 0)
	made := w.clk.Now()
	want := map[string]struct {
		status  list.Status
		changed time.Time
		waiting bool
		opened  bool
	}{}
	ask := func(suffix string, version int64, mode string) string {
		return w.escalated(tenantA, suffix, version, mode, nil)
	}
	put := func(ref string, s list.Status, at time.Time, waiting, opened bool) {
		want[ref] = struct {
			status  list.Status
			changed time.Time
			waiting bool
			opened  bool
		}{s, at, waiting, opened}
	}
	put(ask("wait1", v, "GOVERNED"), list.WaitingToOpen, made, true, false)
	put(ask("wait2", v, "ASSISTED"), list.WaitingToOpen, made, true, false)
	put(ask("none1", unset, "GOVERNED"), list.NotConfigured, time.Time{}, true, false)
	put(ask("dark1", v, "SHADOW"), list.NotSentShadow, time.Time{}, false, false)
	put(ask("dark2", unset, "SHADOW"), list.NotSentShadow, time.Time{}, false, false)
	opened, both, seen, step, late, noneOpened, noneStep := ask("open1", v, "GOVERNED"), ask("open2", v, "ASSISTED"), ask("open3", v, "ASSISTED"), ask("step1", v, "GOVERNED"), ask("late1", v, "ASSISTED"), ask("none2", unset, "ASSISTED"), ask("none3", unset, "ASSISTED")
	w.clk.Advance(time.Minute)
	at := w.clk.Now()
	for _, ref := range []string{opened, both, seen, noneOpened} {
		w.open(tenantA, ref)
	}
	w.clk.Advance(time.Minute)
	later := w.verified(tenantA, both, "STEP_VERIFIED")
	w.verified(tenantA, seen, "OPENED")
	w.verified(tenantA, step, "STEP_VERIFIED")
	w.verified(tenantA, noneStep, "STEP_VERIFIED")
	w.verified(tenantA, late, "STEP_VERIFIED")
	put(opened, list.DeliveredOpened, at, false, true)
	put(both, list.DeliveredOpened, at, false, true)
	put(seen, list.DeliveredOpened, at, false, true)
	put(step, list.Delivered, later, false, false)
	put(noneStep, list.Delivered, later, false, false)
	put(noneOpened, list.NotConfigured, time.Time{}, false, true) // an opening proves nothing with no setting, and it is not waiting either
	w.clk.Advance(time.Minute)
	put(late, list.DeliveredOpened, w.clk.Now(), false, true) // opened after its step was verified: who opened it is what the console says last
	w.open(tenantA, late)
	w.exec(`UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, tenantA) // stops writes, never the console
	rows, waits := w.list(tenantA, false, 0, 100).Rows, 0
	if len(rows) != len(want) {
		t.Errorf("%d rows, want %d", len(rows), len(want))
	}
	for _, r := range rows {
		c := want[r.Ref]
		if r.Status != c.status || !r.ChangedAt.Equal(c.changed) || r.Waiting != c.waiting || (r.OpenedBy == operator) != c.opened || r.OpenedAt.IsZero() == c.opened {
			t.Errorf("%+v; want %+v", r, c)
		}
		if r.Waiting {
			waits++
		}
	}
	if n := w.waiting(tenantA); n != 3 || waits != n {
		t.Errorf("%d waiting and %d rows that wait, want 3 of each", n, waits)
	}
	if n := w.waiting(tenantB); n != 0 {
		t.Errorf("the other tenant has %d waiting", n)
	}
}

// A2049: an age is read on one clock, never negative, and a jump of that clock changes neither what waits nor how many.
func TestAnAgeIsNeverNegative(t *testing.T) {
	w := newWorld(t)
	ref := w.escalated(tenantA, "age1", w.chosen(tenantA, "Operator console", 0), "ASSISTED", nil)
	made := w.clk.Now()
	for _, c := range []struct{ now, want time.Duration }{{0, 0}, {time.Second, time.Second}, {-26 * time.Hour, 0}, {26 * time.Hour, 26 * time.Hour}} {
		w.clk = clock.NewManual(made.Add(c.now))
		r := w.row(tenantA, ref)
		if r.Age != c.want || r.Status != list.WaitingToOpen || !r.CreatedAt.Equal(made) || w.waiting(tenantA) != 1 {
			t.Errorf("at %v: %+v, %d waiting; want age %v and one waiting", c.now, r, w.waiting(tenantA), c.want)
		}
		if got := list.Age(made.Add(c.now), made); got != c.want {
			t.Errorf("Age at %v = %v, want %v", c.now, got, c.want)
		}
	}
}

// A2044: a target the decision did not confirm is said to be not confirmed, and nothing of it is shown, not even when the event of an older or a wrong writer carries it.
func TestWhatIsNotConfirmedIsNeverShown(t *testing.T) {
	w := newWorld(t)
	masked := "syn.item:****8213"
	for suffix, c := range map[string]struct {
		handoff   any
		confirmed bool
		shown     string
	}{
		"says1": {map[string]any{"target_confirmed": true, "target_masked": masked}, true, masked},
		"sayn1": {map[string]any{"target_confirmed": false}, false, ""},
		"both1": {map[string]any{"target_confirmed": false, "target_masked": masked, "evidence_ref": "ctx_01"}, false, ""},
		"none1": {map[string]any{"target_masked": masked, "evidence_ref": "ctx_01"}, false, ""},
		"text1": {map[string]any{"target_confirmed": "true", "target_masked": masked}, false, ""},
		"late1": {map[string]any{"target_confirmed": nil, "target_masked": masked}, false, ""},
		"null1": {nil, false, ""},
		"list1": {[]string{masked}, false, ""},
	} {
		r := w.row(tenantA, w.escalated(tenantA, suffix, unset, "", map[string]any{"handoff": c.handoff, "candidates": []string{masked, "syn.item:****0001"}, "candidate_count": 2}))
		if r.TargetConfirmed != c.confirmed || r.TargetMasked != c.shown || r.EvidenceRef != "" {
			t.Errorf("%s: %+v", suffix, r)
		}
	}
}

// A step's own ESCALATE, an ALLOW and another writer's event are no handoffs.
func TestOnlyAnEscalateOfItsOwnIsListed(t *testing.T) {
	w := newWorld(t)
	w.escalated(tenantA, "own1", unset, "ASSISTED", nil)
	w.escalated(tenantA, "step9", unset, "", map[string]any{"disposition_decision_id": "dec_own1"})
	w.escalated(tenantA, "allow1", unset, "", map[string]any{"decision_outcome": "ALLOW"})
	if p := w.list(tenantA, false, 0, 10); len(p.Rows) != 1 || p.Rows[0].Ref != "hof_own1" || w.waiting(tenantA) != 1 {
		t.Fatalf("%+v; want hof_own1 alone", p.Rows)
	}
}

// Two investigations of one matter: the list names neither, because it cannot tell whose handoff it is.
func TestAHandoffOfTwoInvestigationsNamesNeither(t *testing.T) {
	w := newWorld(t)
	w.escalated(tenantA, "two1", unset, "ASSISTED", nil)
	for n, want := range []string{"", "inv_two1", ""} {
		if n > 0 {
			w.investigation(tenantA, fmt.Sprintf("inv_two%d", n), "corr_two1")
		}
		if got := w.row(tenantA, "hof_two1").InvestigationID; got != want {
			t.Errorf("with %d investigations: %q, want %q", n, got, want)
		}
	}
}

// A handoff shows the choice it was bound to, not a later one.
func TestALaterChoiceDoesNotChangeWhatAHandoffSays(t *testing.T) {
	w := newWorld(t)
	v := w.chosen(tenantA, "First desk", 0)
	ref := w.escalated(tenantA, "own1", v, "ASSISTED", nil)
	w.chosen(tenantA, "Second desk", v)
	if r := w.row(tenantA, ref); r.Label != "First desk" {
		t.Errorf("%+v", r)
	}
}

func TestThePagesHoldEveryHandoffOnceNewestFirst(t *testing.T) {
	w := newWorld(t)
	v := w.chosen(tenantA, "Operator console", 0)
	var want []string
	for i := range 5 {
		want = append([]string{w.escalated(tenantA, fmt.Sprintf("p%d", i), v, "GOVERNED", nil)}, want...)
	}
	walk := func(unopened bool) (got []string) {
		for before, pages := int64(0), 0; pages < 10; pages++ {
			p := w.list(tenantA, unopened, before, 2)
			for _, r := range p.Rows {
				got = append(got, r.Ref)
			}
			if p.Next == 0 {
				return got
			}
			before = p.Next
		}
		return got
	}
	if got := walk(false); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	w.open(tenantA, "hof_p1")
	w.open(tenantA, "hof_p4")
	if got := walk(true); !reflect.DeepEqual(got, []string{"hof_p3", "hof_p2", "hof_p0"}) || w.waiting(tenantA) != 3 {
		t.Errorf("unopened %v, %d waiting", got, w.waiting(tenantA))
	}
	if got := walk(false); !reflect.DeepEqual(got, want) {
		t.Errorf("an opened handoff left the whole list: %v", got)
	}
	if p := w.list(tenantA, false, 0, 5); len(p.Rows) != 5 || p.Next != 0 {
		t.Errorf("a full last page: %d rows, next %d", len(p.Rows), p.Next)
	}
	for _, bad := range []struct {
		before int64
		size   int
	}{{0, 0}, {0, -1}, {-1, 1}} {
		if _, err := list.Read(ctx(t), w.logins["admin "+tenantA], w.clk, false, bad.before, bad.size); !errors.Is(err, list.ErrPage) {
			t.Errorf("%+v: %v, want ErrPage", bad, err)
		}
	}
	if _, err := list.Read(ctx(t), w.logins["admin "+tenantA], nil, false, 0, 1); !errors.Is(err, list.ErrPage) {
		t.Errorf("no clock: %v", err)
	}
}

// A1891: loading, listing, counting or prefetching writes nothing. One tenant's list holds nothing of another's, and a login of another power reads none.
func TestListingWritesNothingAndIsTheTenantsOwn(t *testing.T) {
	w := newWorld(t)
	w.escalated(tenantA, "mine1", w.chosen(tenantA, "Operator console", 0), "GOVERNED", nil)
	w.escalated(tenantB, "theirs1", w.chosen(tenantB, "Operator console", 0), "GOVERNED", nil)
	state := func() (n int) {
		if err := w.admin.QueryRow(ctx(t), `SELECT (SELECT count(*) FROM record_event) + (SELECT count(*) FROM handoff_opened) + (SELECT count(*) FROM handoff_verified)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := state()
	for tenant, want := range map[string]string{tenantA: "hof_mine1", tenantB: "hof_theirs1"} {
		for range 3 {
			if p := w.list(tenant, true, 0, 10); len(p.Rows) != 1 || p.Rows[0].Ref != want || w.waiting(tenant) != 1 {
				t.Fatalf("%s lists %+v, want %s alone", tenant, p.Rows, want)
			}
		}
	}
	w.tx(w.logins["admin "+tenantA], func(tx pgx.Tx) error { // a read-only transaction is enough
		if _, err := tx.Exec(ctx(t), `SET TRANSACTION READ ONLY`); err != nil {
			return err
		}
		if _, err := list.Waiting(ctx(t), tx); err != nil {
			return err
		}
		_, err := list.Read(ctx(t), tx, w.clk, false, 0, 1)
		return err
	})
	if after := state(); after != before {
		t.Errorf("listing wrote %d rows", after-before)
	}
	refused := func(name, code string, err error) {
		t.Helper()
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != code {
			t.Errorf("%s: %v, want %s", name, err, code)
		}
	}
	for _, emitter := range emitters[1:] {
		_, err := list.Read(ctx(t), w.logins[emitter+" "+tenantA], w.clk, false, 0, 1)
		refused(emitter+" lists", "42501", err)
		_, err = list.Waiting(ctx(t), w.logins[emitter+" "+tenantA])
		refused(emitter+" counts", "42501", err)
	}
	for q, code := range map[string]string{`SELECT 1 FROM handoff_verified`: "42501", `SELECT 1 FROM handoff_item`: "42501",
		`SELECT * FROM handoff_list_t(NULL, NULL, 1)`: "22023", `SELECT * FROM handoff_list_t(true, NULL, NULL)`: "22023", `SELECT * FROM handoff_list_t(true, NULL, 0)`: "22023"} {
		_, err := w.logins["admin "+tenantA].Exec(ctx(t), q)
		refused(q, code, err)
	}
}
