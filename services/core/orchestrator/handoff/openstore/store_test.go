package openstore_test

// EXE-18 (REQ-TRU-010, REQ-SEC-004, REQ-AUD-001; INV-12, INV-30; A1879, A1891; EC-E16): the one opening of a handoff, on a real PostgreSQL with every migration. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
	corr    = "corr_handoff0001"
	opOne   = "operator:op_synthetic_1"
	opTwo   = "operator:op_synthetic_2"
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// failingIDs refuses Record event ids while fail is set, so that an append fails (EC-E16).
type failingIDs struct {
	mu    sync.Mutex
	inner chain.IDSource
	fail  bool
}

func (f *failingIDs) ID(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

type world struct {
	t                 *testing.T
	admin             *pgxpool.Pool
	clk               *clock.Manual
	ids               *failingIDs
	app               *chain.Appender
	adm, trust, outco map[string]*pgxpool.Pool
	store             *openstore.Store
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	w := &world{t: t, admin: admin, clk: clk, ids: &failingIDs{inner: ids.New(clk, nil)}, adm: map[string]*pgxpool.Pool{}, trust: map[string]*pgxpool.Pool{}, outco: map[string]*pgxpool.Pool{}}
	w.app = &chain.Appender{Clock: clk, IDs: w.ids, Signers: recordsig.All(t, admin, "openstore", nil)}
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.adm[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
		w.trust[id] = testpg.EmitterLogin(t, admin, dsn, id, "core-trust")
		w.outco[id] = testpg.TenantLogin(t, admin, dsn, "outcome_rw", id)
	}
	w.store = &openstore.Store{Appender: w.app}
	return w
}

// decided puts a decision of Trust on the tenant's Record and returns the reference its handoff would have.
func (w *world) decided(tenant, suffix, outcome, mode string) string {
	w.t.Helper()
	p := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": outcome}
	if mode != "" {
		p["mode"] = mode
	}
	return w.decision(tenant, suffix, p)
}

// decidedStep is Trust's own ESCALATE on one step of a handoff: it names the disposition it follows, so it is no handoff of its own.
func (w *world) decidedStep(tenant, suffix, disposition string) string {
	return w.decision(tenant, suffix, map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE", "disposition_decision_id": disposition})
}

func (w *world) decision(tenant, suffix string, p map[string]any) string {
	w.t.Helper()
	w.tx(w.trust[tenant], func(tx pgx.Tx) error {
		_, err := w.app.Append(ctx(w.t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-trust", Actor: "core-trust", EventType: "DECISION_MADE", ObjectRef: "dec_" + suffix, Payload: p})
		return err
	})
	return "hof_" + suffix
}

func (w *world) tx(p *pgxpool.Pool, f func(pgx.Tx) error) {
	w.t.Helper()
	if err := inTx(ctx(w.t), p, f); err != nil {
		w.t.Fatal(err)
	}
}

func inTx(c context.Context, p *pgxpool.Pool, f func(pgx.Tx) error) error {
	tx, err := p.Begin(c)
	if err != nil {
		return err
	}
	defer tx.Rollback(c) //nolint:errcheck // a commit makes it a no-op
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit(c)
}

func (w *world) open(login, tenant, operator, ref string) (o openstore.Opening, first bool, err error) {
	err = inTx(ctx(w.t), w.adm[login], func(tx pgx.Tx) error {
		var ferr error
		o, first, ferr = w.store.Open(ctx(w.t), tx, tenant, operator, ref)
		return ferr
	})
	return o, first, err
}

// counts are the openings and the HANDOFF_OPENED events of every tenant.
func (w *world) counts() (rows, events int) {
	w.t.Helper()
	if err := w.admin.QueryRow(ctx(w.t), `SELECT (SELECT count(*) FROM handoff_opened), (SELECT count(*) FROM record_event WHERE event_type = 'HANDOFF_OPENED')`).Scan(&rows, &events); err != nil {
		w.t.Fatal(err)
	}
	return rows, events
}

func (w *world) want(rows, events int, why string) {
	w.t.Helper()
	if r, e := w.counts(); r != rows || e != events {
		w.t.Fatalf("%s: %d rows and %d events; want %d and %d", why, r, e, rows, events)
	}
}

// A1891: the first opening writes one event and one row that say who, when and which; a second, by anyone, changes nothing and answers the first.
func TestAHandoffIsOpenedOnce(t *testing.T) {
	w := newWorld(t)
	ref := w.decided(tenantA, "01HANDOFF", "ESCALATE", "GOVERNED")
	w.want(0, 0, "before anybody opened it")

	o1, first, err := w.open(tenantA, tenantA, opOne, ref)
	if err != nil || !first {
		t.Fatalf("first opening: %v, first %v", err, first)
	}
	if o1.OpenedBy != opOne || o1.HandoffRef != ref || !o1.OpenedAt.Equal(w.clk.Now()) || o1.EventID == "" {
		t.Fatalf("opening %+v", o1)
	}
	var actor, by, object, payload, correlation, version string
	if err := w.admin.QueryRow(ctx(t), `SELECT actor, written_by, object_ref, payload::text, correlation_id, schema_version FROM record_event WHERE event_id = $1`, o1.EventID).Scan(&actor, &by, &object, &payload, &correlation, &version); err != nil {
		t.Fatal(err)
	}
	if actor != opOne || by != "admin" || object != ref || payload != `{"handoff_ref": "`+ref+`"}` || correlation != corr || version != "4.13" {
		t.Fatalf("event: actor %s by %s object %s payload %s correlation %s version %s", actor, by, object, payload, correlation, version)
	}

	w.clk.Advance(time.Hour)
	for _, who := range []string{opOne, opTwo} {
		o2, first, err := w.open(tenantA, tenantA, who, ref)
		if err != nil || first || o2 != o1 {
			t.Fatalf("second opening by %s: %+v first %v err %v; want the first unchanged", who, o2, first, err)
		}
	}
	w.want(1, 1, "after three openings")
}

// Many operators at once: one opening wins, everybody reads it, one event is on the Record.
func TestOpenedAtOnceIsStillOneOpening(t *testing.T) {
	w := newWorld(t)
	ref := w.decided(tenantA, "01RACE", "ESCALATE", "ASSISTED")
	const n = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	firsts, seen := 0, map[string]bool{}
	c := ctx(t)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := inTx(c, w.adm[tenantA], func(tx pgx.Tx) error {
				o, first, err := w.store.Open(c, tx, tenantA, opOne, ref)
				if err == nil {
					mu.Lock()
					defer mu.Unlock()
					seen[o.EventID] = true
					if first {
						firsts++
					}
				}
				return err
			})
			if err != nil {
				t.Errorf("open: %v", err)
			}
		}()
	}
	wg.Wait()
	if firsts != 1 || len(seen) != 1 {
		t.Fatalf("%d first openings, %d events answered; want 1 and 1", firsts, len(seen))
	}
	w.want(1, 1, "after the race")
}

// REQ-SEC-004, INV-12: another tenant's operator learns nothing and writes nothing, whichever tenant it names. A decision that is no ESCALATE, a SHADOW one and an unknown one are refused.
func TestWhatCannotBeOpened(t *testing.T) {
	w := newWorld(t)
	ref := w.decided(tenantA, "01MINE", "ESCALATE", "ASSISTED")
	reject := w.decided(tenantA, "01REJECT", "REJECT", "")
	shadow := w.decided(tenantA, "01SHADOW", "ESCALATE", "SHADOW")
	w.tx(w.adm[tenantA], func(tx pgx.Tx) error { // a decision event that Trust did not write is no decision
		_, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "admin", Actor: "admin", EventType: "DECISION_MADE", ObjectRef: "dec_01FORGED", Payload: map[string]any{"decision_id": "dec_01FORGED", "decision_outcome": "ESCALATE"}})
		return err
	})
	step := w.decidedStep(tenantA, "01STEP", "dec_01MINE")
	for name, c := range map[string]struct {
		login, tenant, operator, ref string
		want                         error
	}{
		"another tenant's operator":           {tenantB, tenantB, opOne, ref, openstore.ErrNotFound},
		"another login that names the tenant": {tenantB, tenantA, opOne, ref, openstore.ErrNotFound},
		"a login that names another tenant":   {tenantA, tenantB, opOne, ref, openstore.ErrNotFound},
		"an unknown handoff":                  {tenantA, tenantA, opOne, "hof_01NONE", openstore.ErrNotFound},
		"a decision that is no ESCALATE":      {tenantA, tenantA, opOne, reject, openstore.ErrNotFound},
		"a step of a handoff Trust escalated": {tenantA, tenantA, opOne, step, openstore.ErrNotFound},
		"a decision Trust did not write":      {tenantA, tenantA, opOne, "hof_01FORGED", openstore.ErrNotFound},
		"a SHADOW handoff":                    {tenantA, tenantA, opOne, shadow, openstore.ErrShadow},
		"no reference":                        {tenantA, tenantA, opOne, "", openstore.ErrInvalid},
		"a decision id":                       {tenantA, tenantA, opOne, "dec_01MINE", openstore.ErrInvalid},
		"a wildcard":                          {tenantA, tenantA, opOne, "hof_%", openstore.ErrInvalid},
		"a trailing line":                     {tenantA, tenantA, opOne, ref + "\n", openstore.ErrInvalid},
		"no operator":                         {tenantA, tenantA, "", ref, openstore.ErrInvalid},
		"a service":                           {tenantA, tenantA, "admin", ref, openstore.ErrInvalid},
		"an approver":                         {tenantA, tenantA, "approver:ap_synthetic_1", ref, openstore.ErrInvalid},
	} {
		if _, first, err := w.open(c.login, c.tenant, c.operator, c.ref); !errors.Is(err, c.want) || first {
			t.Errorf("%s: first %v, err %v; want %v", name, first, err, c.want)
		}
	}
	if _, _, err := (&openstore.Store{}).Open(ctx(t), nil, tenantA, opOne, ref); !errors.Is(err, openstore.ErrConfig) {
		t.Errorf("no appender: %v", err)
	}
	w.want(0, 0, "after every refusal")
}

// EC-E16: when the Record refuses the event, nothing is stored; the next try opens it.
func TestNoEventNoOpening(t *testing.T) {
	w := newWorld(t)
	ref := w.decided(tenantA, "01RECORD", "ESCALATE", "ASSISTED")
	w.ids.mu.Lock()
	w.ids.fail = true
	w.ids.mu.Unlock()
	if _, _, err := w.open(tenantA, tenantA, opOne, ref); err == nil {
		t.Fatal("opened without its Record event")
	}
	w.want(0, 0, "after the refused append")
	w.ids.mu.Lock()
	w.ids.fail = false
	w.ids.mu.Unlock()
	if _, first, err := w.open(tenantA, tenantA, opOne, ref); err != nil || !first {
		t.Fatalf("the next try: %v, first %v", err, first)
	}
	w.want(1, 1, "after the next try")
}

// The caller owns the transaction (the open route spends its token in it): a rollback after Open leaves nothing.
func TestARolledBackOpeningNeverHappened(t *testing.T) {
	w := newWorld(t)
	ref := w.decided(tenantA, "01ROLL", "ESCALATE", "ASSISTED")
	boom := errors.New("synthetic: the token was spent already")
	err := inTx(ctx(t), w.adm[tenantA], func(tx pgx.Tx) error {
		if _, _, err := w.store.Open(ctx(t), tx, tenantA, opOne, ref); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	w.want(0, 0, "after the rollback")
}

// The database holds the rules on its own: no other login calls the functions, nobody writes the table directly, a row that disagrees with its event is refused for the owner too, and no row is edited or removed.
func TestTheDatabaseKeepsTheOpening(t *testing.T) {
	w := newWorld(t)
	ref := w.decided(tenantA, "01ROW", "ESCALATE", "ASSISTED")
	other := w.decided(tenantA, "01OTHER", "ESCALATE", "ASSISTED")
	shadow := w.decided(tenantA, "01SHADE", "ESCALATE", "SHADOW")
	o, _, err := w.open(tenantA, tenantA, opOne, ref)
	if err != nil {
		t.Fatal(err)
	}
	code := func(p *pgxpool.Pool, sql string, args ...any) string {
		t.Helper()
		_, err := p.Exec(ctx(t), sql, args...)
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			return pg.Code
		}
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return "ok"
	}
	const insert = `INSERT INTO handoff_opened (tenant_id, handoff_ref, opened_by, opened_at, event_id) VALUES ($1, $2, $3, $4, $5)`
	for name, c := range map[string]struct{ got, want string }{
		"trust's emitter locks":             {code(w.trust[tenantA], `SELECT * FROM handoff_open_lock_t($1)`, ref), "42501"},
		"trust's emitter applies":           {code(w.trust[tenantA], `SELECT handoff_open_apply_t($1)`, o.EventID), "42501"},
		"outcome applies":                   {code(w.outco[tenantA], `SELECT handoff_open_apply_t($1)`, o.EventID), "42501"},
		"another tenant applies the event":  {code(w.adm[tenantB], `SELECT handoff_open_apply_t($1)`, o.EventID), "23000"},
		"the event is applied twice":        {code(w.adm[tenantA], `SELECT handoff_open_apply_t($1)`, o.EventID), "23505"},
		"the admin login writes the table":  {code(w.adm[tenantA], insert, tenantA, other, opOne, o.OpenedAt, o.EventID), "42501"},
		"the owner reuses another's event":  {code(w.admin, insert, tenantA, other, opOne, o.OpenedAt, o.EventID), "23000"},
		"the owner names another time":      {code(w.admin, insert, tenantA, ref, opOne, o.OpenedAt.Add(time.Second), o.EventID), "23000"},
		"the row is edited":                 {code(w.admin, `UPDATE handoff_opened SET opened_by = $1`, opTwo), "23000"},
		"the row is deleted":                {code(w.admin, `DELETE FROM handoff_opened`), "23000"},
		"the table is truncated":            {code(w.admin, `TRUNCATE handoff_opened`), "23000"},
		"outcome looks for the disposition": {code(w.outco[tenantA], `SELECT * FROM handoff_disposition($1)`, ref), "42501"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", name, c.got, c.want)
		}
	}
	// A definer function of the tables' own writer role, called by the tenant's own login, is the one way to reach the row's trigger past handoff_open_apply_t: a row that disagrees with its event is refused there too.
	if _, err := w.admin.Exec(ctx(t), `GRANT CREATE ON SCHEMA public TO record_append;
		CREATE FUNCTION test_opened_insert(r text, b text, a timestamptz, e text) RETURNS void LANGUAGE sql SECURITY DEFINER AS $$ INSERT INTO handoff_opened (tenant_id, handoff_ref, opened_by, opened_at, event_id) VALUES ('ten_aa', r, b, a, e) $$;
		ALTER FUNCTION test_opened_insert(text, text, timestamptz, text) OWNER TO record_append; REVOKE CREATE ON SCHEMA public FROM record_append; GRANT EXECUTE ON FUNCTION test_opened_insert(text, text, timestamptz, text) TO record_emitter`); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		ref, by string
		at      time.Time
		event   string
		want    string
	}{
		"the event's own values, again": {ref, opOne, o.OpenedAt, o.EventID, "23505"},
		"another handoff":               {other, opOne, o.OpenedAt, o.EventID, "23000"},
		"another operator":              {ref, opTwo, o.OpenedAt, o.EventID, "23000"},
		"another time":                  {ref, opOne, o.OpenedAt.Add(time.Second), o.EventID, "23000"},
		"no such event":                 {ref, opOne, o.OpenedAt, "recev_01NONE", "23000"},
	} {
		if got := code(w.adm[tenantA], `SELECT test_opened_insert($1, $2, $3, $4)`, c.ref, c.by, c.at, c.event); got != c.want {
			t.Errorf("a row with %s: %s, want %s", name, got, c.want)
		}
	}
	// An event written past the store, for a handoff made in SHADOW or for none at all, opens nothing.
	for _, r := range []string{shadow, "hof_01NONE"} {
		err := inTx(ctx(t), w.adm[tenantA], func(tx pgx.Tx) error {
			ev, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "admin", Actor: opOne, EventType: "HANDOFF_OPENED", ObjectRef: r, Payload: map[string]any{"handoff_ref": r}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx(t), `SELECT handoff_open_apply_t($1)`, ev.EventID)
			return err
		})
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23000" {
			t.Errorf("%s: %v; want 23000", r, err)
		}
	}
	w.want(1, 1, "after every attempt")
	for tenant, want := range map[string]int{tenantA: 1, tenantB: 0} {
		var n int
		if err := w.outco[tenant].QueryRow(ctx(t), `SELECT count(*) FROM handoff_opened`).Scan(&n); err != nil || n != want {
			t.Errorf("Outcome of %s reads %d openings (%v), want %d", tenant, n, err, want)
		}
	}
}
