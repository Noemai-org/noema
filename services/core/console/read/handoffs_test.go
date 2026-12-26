package read_test

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-004, REQ-TRU-010; INV-04, INV-12, AGENT-21; A1875, A2044, A2049, A2050): what the console reads of its own tenant's handoffs, on a real PostgreSQL with every
// migration, through the read-only console login. The handoffs are HO's (EXE-18): this package reads the list and the count that migration 0094 gives, and builds none of its own. All data is SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/read"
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
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

type world struct {
	t       *testing.T
	dsn     string
	n       int
	admin   *pgxpool.Pool
	clk     *clock.Manual
	rec     *chain.Appender
	trust   map[string]*pgxpool.Pool
	opener  map[string]*pgxpool.Pool
	console map[string]*read.DB
	raw     map[string]*pgxpool.Pool
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC))
	w := &world{t: t, dsn: dsn, admin: admin, clk: clk, trust: map[string]*pgxpool.Pool{}, opener: map[string]*pgxpool.Pool{}, console: map[string]*read.DB{}, raw: map[string]*pgxpool.Pool{}}
	w.rec = &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "console-handoffs", nil)}
	for _, tenant := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tenant); err != nil {
			t.Fatal(err)
		}
		w.trust[tenant] = testpg.EmitterLogin(t, admin, dsn, tenant, "core-trust")
		w.opener[tenant] = testpg.EmitterLogin(t, admin, dsn, tenant, "admin")
		w.raw[tenant] = testpg.TenantLogin(t, admin, dsn, "console_read", tenant)
		d, err := read.New(w.raw[tenant], 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		w.console[tenant] = d
	}
	return w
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

// chosen makes version 1 of the tenant's default setting: the console is where handoffs go.
func (w *world) chosen(tenant string) {
	w.t.Helper()
	r, err := settings.Parse([]byte(`{"schema_version":"1.0","capability_id":"","expected_version":0,"destination":"CONSOLE_ONLY","label":"Operator console"}`))
	if err != nil {
		w.t.Fatal(err)
	}
	w.tx(w.opener[tenant], func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: w.rec}).Set(ctx(w.t), tx, tenant, operator, "corr_setting01", r)
		return err
	})
}

// escalated puts a handoff on the Record: an ESCALATE decision in the given mode, bound to version 1 of the setting.
func (w *world) escalated(tenant, suffix, mode string, reason string, confirmed bool) string {
	w.t.Helper()
	p := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE", "mode": mode, "handoff_setting": map[string]any{"capability_id": "", "config_version": 1},
		"reason_codes": []string{reason}, "handoff": map[string]any{"unresolved": "syn.cap.one", "target_confirmed": confirmed, "target_masked": "syn.item:****8213", "evidence_ref": "ctx_01"}}
	version, _ := contracts.EventMinor("DECISION_MADE")
	w.tx(w.trust[tenant], func(tx pgx.Tx) error {
		_, err := w.rec.Append(ctx(w.t), tx, chain.Event{TenantID: tenant, CorrelationID: "corr_" + suffix, WrittenBy: "core-trust", Actor: "core-trust", EventType: "DECISION_MADE", ObjectRef: "dec_" + suffix, SchemaVersion: version, Payload: p})
		return err
	})
	return "hof_" + suffix
}

func (w *world) open(tenant, ref string) {
	w.t.Helper()
	w.tx(w.opener[tenant], func(tx pgx.Tx) error {
		_, _, err := (&openstore.Store{Appender: w.rec}).Open(ctx(w.t), tx, tenant, operator, ref)
		return err
	})
}

func (w *world) events(tenant string) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(w.t), `SELECT count(*) FROM record_event WHERE tenant_id = $1`, tenant).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// The console login reads its own tenant's handoffs and how many wait, from one instant, the way HO's list reads them for the control plane.
func TestTheConsoleLoginReadsItsOwnTenantsHandoffsAndTheCount(t *testing.T) {
	w := newWorld(t)
	w.chosen(tenantA)
	waiting := w.escalated(tenantA, "w1", "GOVERNED", "STALE", true)
	w.clk.Advance(time.Minute)
	opened := w.escalated(tenantA, "o1", "ASSISTED", "STALE", false)
	w.open(tenantA, opened)
	w.clk.Advance(time.Minute)
	shadow := w.escalated(tenantA, "s1", "SHADOW", "STALE", true)
	w.clk.Advance(30 * time.Second)

	p, err := w.console[tenantA].Handoffs(ctx(t), w.clk, false, 0, 10)
	if err != nil {
		t.Fatalf("the console login cannot read the list: %v", err)
	}
	if p.Waiting != 1 || len(p.Rows) != 3 || p.Next != 0 {
		t.Fatalf("waiting %d, rows %d, next %d; want 1, 3, 0", p.Waiting, len(p.Rows), p.Next)
	}
	by := map[string]list.Row{}
	for _, r := range p.Rows {
		by[r.Ref] = r
	}
	if r := by[waiting]; r.Status != list.WaitingToOpen || !r.Waiting || r.Age != 150*time.Second || !r.TargetConfirmed || r.Reason != "STALE" {
		t.Errorf("waiting: %+v", r)
	}
	if r := by[opened]; r.Status != list.DeliveredOpened || r.Waiting || r.OpenedBy != operator || r.TargetConfirmed {
		t.Errorf("opened: %+v", r)
	}
	if r := by[shadow]; r.Status != list.NotSentShadow || r.Waiting {
		t.Errorf("shadow: %+v", r)
	}
	u, err := w.console[tenantA].Handoffs(ctx(t), w.clk, true, 0, 10)
	if err != nil || len(u.Rows) != 2 || u.Waiting != 1 {
		t.Errorf("the unopened filter: %+v %v", u, err)
	}
	n, err := w.console[tenantA].HandoffsWaiting(ctx(t))
	if err != nil || n != 1 {
		t.Errorf("the count alone: %d %v", n, err)
	}
}

// REQ-SEC-004, INV-12: another tenant's console login reads none of it, and no argument names a tenant.
func TestAnotherTenantsConsoleLoginReadsNoneOfIt(t *testing.T) {
	w := newWorld(t)
	w.chosen(tenantA)
	w.chosen(tenantB)
	w.escalated(tenantA, "w1", "GOVERNED", "STALE", true)
	p, err := w.console[tenantB].Handoffs(ctx(t), w.clk, false, 0, 10)
	if err != nil || len(p.Rows) != 0 || p.Waiting != 0 {
		t.Fatalf("tenant B reads %+v %v", p, err)
	}
	if n, err := w.console[tenantB].HandoffsWaiting(ctx(t)); err != nil || n != 0 {
		t.Errorf("tenant B's count %d %v", n, err)
	}
	if n, _ := w.console[tenantA].HandoffsWaiting(ctx(t)); n != 1 {
		t.Errorf("tenant A's count %d, want 1", n)
	}
}

// Reading never opens a handoff and never writes: the Record has the same events after a read as before (A1891: listing never opens).
func TestReadingWritesNothingAndOpensNothing(t *testing.T) {
	w := newWorld(t)
	w.chosen(tenantA)
	w.escalated(tenantA, "w1", "GOVERNED", "STALE", true)
	before := w.events(tenantA)
	for range 3 {
		if _, err := w.console[tenantA].Handoffs(ctx(t), w.clk, false, 0, 10); err != nil {
			t.Fatal(err)
		}
		if _, err := w.console[tenantA].HandoffsWaiting(ctx(t)); err != nil {
			t.Fatal(err)
		}
	}
	var opened int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM handoff_opened`).Scan(&opened); err != nil || opened != 0 || w.events(tenantA) != before {
		t.Errorf("opened rows %d (%v), events %d -> %d", opened, err, before, w.events(tenantA))
	}
}

// A login that is not a console login, and the console's own login after its tenant mapping is gone, read nothing: the database answers 42501 and the read says only that it is unavailable.
func TestALoginWithNoConsoleMappingReadsNothing(t *testing.T) {
	w := newWorld(t)
	w.chosen(tenantA)
	w.escalated(tenantA, "w1", "GOVERNED", "STALE", true)
	other, err := read.New(w.trust[tenantA], 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Handoffs(ctx(t), w.clk, false, 0, 10); err == nil {
		t.Error("a trust login read the handoffs through the console's read")
	}
	if _, err := other.HandoffsWaiting(ctx(t)); err == nil {
		t.Error("a trust login read the count through the console's read")
	}
	if _, err := w.console[tenantA].Handoffs(ctx(t), nil, false, 0, 10); err == nil {
		t.Error("a read with no clock was answered")
	}
	if _, err := w.console[tenantA].Handoffs(ctx(t), w.clk, false, 0, 0); err == nil {
		t.Error("a page of no size was answered")
	}
}

// The clock jumps back behind a handoff: its age is 0, never negative (the age is the reader's, and a wrong clock is not a negative wait).
func TestAClockThatJumpedBackGivesAgeZero(t *testing.T) {
	w := newWorld(t)
	w.chosen(tenantA)
	w.escalated(tenantA, "w1", "GOVERNED", "STALE", true)
	back := clock.NewManual(w.clk.Now().Add(-time.Hour))
	p, err := w.console[tenantA].Handoffs(ctx(t), back, false, 0, 10)
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Age != 0 {
		t.Fatalf("%+v %v", p, err)
	}
}
