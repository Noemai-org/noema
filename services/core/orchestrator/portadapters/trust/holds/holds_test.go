package holds_test

// TRU-14, R16, R20 of 2 Jan 2027, O4 (REQ-TRU-010, REQ-STM-001, REQ-AUD-001; INV-03, INV-11, INV-21, INV-30; EC-E16; SYNTHETIC): hold.Admit over the Record. A hold is an ACTION_HELD written by
// Trust before anything else happens; an open hold is one with no closing event; the counts and the operator's list are read from the Record; the list is paged by a cursor; HOLD_EXPIRED closes a
// hold that has outlived its age. Real PostgreSQL, the real chain and SYNTHETIC keys. The ceilings and the page size are injected: no default exists in code.

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/holds"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/hold"
)

const (
	tenant = "ten_aa"
	userA  = "usr_01J9X3ABCDEFGHJKMNPQRSTVWX"
	userB  = "usr_01J9X3ABCDEFGHJKMNPQRSTVWY"
)

var epoch = time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)

type world struct {
	admin    *pgxpool.Pool
	store    *holds.Store
	clk      *clock.Manual
	reader   *pgxpool.Pool
	trust    *pgxpool.Pool
	appender *chain.Appender
	events   hold.EventLimits // the event cap this world is built with; zero means none
	cfg      holds.Config
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// newWorld builds a store over the ceilings and page size it is given, as a deployment would read them from configuration.
func newWorld(t *testing.T, limits hold.Limits, page int) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A')`, tenant); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(epoch)
	idg := ids.New(clk, rand.New(rand.NewSource(1)))
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", tenant)
	reader := testpg.TenantLogin(t, admin, dsn, "record_read", tenant)
	app := &chain.Appender{Clock: clk, IDs: idg, Signers: recordsig.For(t, admin, "holds", nil, "core-trust")}
	s, err := holds.New(holds.Config{TenantID: tenant, Begin: trust, Reader: reader, Appender: app, Clock: clk, Limits: limits, PageSize: page, Events: synthEvents})
	if err != nil {
		t.Fatal(err)
	}
	cfg := holds.Config{TenantID: tenant, Begin: trust, Reader: reader, Appender: app, Clock: clk, Limits: limits, PageSize: page, Events: synthEvents}
	return &world{admin: admin, store: s, clk: clk, reader: reader, trust: trust, appender: app, cfg: cfg}
}

var synthEvents = hold.EventLimits{MaxEventsPerHold: 50, MaxEventsPerTenant: 5000} // SYNTHETIC: the values the Founder set for the bench, injected, never a default

var synth = hold.Limits{PerTenant: 5, PerPrincipal: 2, MaxAge: 60 * time.Minute} // SYNTHETIC: a test value, never a default

func prp(n int) string { return fmt.Sprintf("prp_SYN%04d", n) }

func req(user string, n int) holds.Request {
	return holds.Request{TenantID: tenant, CorrelationID: "corr_ABC123", PrincipalID: user, ProposalID: prp(n), Reason: "AWAITING_AUTHENTICATED_CONFIRMATION"}
}

func TestNoLimitHasADefault(t *testing.T) {
	for name, c := range map[string]holds.Config{"no limits": {PageSize: 10, Events: synthEvents}, "no page size": {Limits: synth, Events: synthEvents}, "a negative page size": {Limits: synth, PageSize: -1, Events: synthEvents}, "no event caps": {Limits: synth, PageSize: 10}, "no tenant event cap": {Limits: synth, PageSize: 10, Events: hold.EventLimits{MaxEventsPerHold: 5}}} {
		if _, err := holds.New(c); !errors.Is(err, holds.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig (a missing value is never replaced by a default)", name, err)
		}
	}
}

// R16: ACTION_HELD is written by Trust, Record first, at major 8, and names the proposal, a word of hold-reason.v1 and when the hold ends if nobody acts.
func TestAHoldIsOneActionHeldEventWithItsExpiry(t *testing.T) {
	w := newWorld(t, synth, 10)
	h, err := w.store.Admit(ctx(t), req(userA, 1))
	if err != nil || h.EventID == "" || !h.ExpiresAt.Equal(epoch.Add(60*time.Minute)) {
		t.Fatalf("admit: %+v %v; want an event and an expiry of one maximum age", h, err)
	}
	rows, err := chain.ReadTenantChain(ctx(t), w.admin, tenant)
	if err != nil || len(rows) != 1 {
		t.Fatalf("the Record holds %d events (%v), want 1", len(rows), err)
	}
	r := rows[0]
	if r.EventType != "ACTION_HELD" || r.SchemaVersion != "8.0" || r.EventID != h.EventID || r.ObjectRef != prp(1) || r.WrittenBy != "core-trust" {
		t.Errorf("event %s %s %s %s %s", r.EventType, r.SchemaVersion, r.EventID, r.ObjectRef, r.WrittenBy)
	}
}

// R20: the counts are read from the Record, per tenant and per principal, and the ceilings refuse the hold that would exceed them with the approved reason.
func TestTheCeilingsAreEnforcedFromTheRecord(t *testing.T) {
	w := newWorld(t, synth, 10)
	for n, u := range []string{userA, userA, userB, userB, userB} {
		if n == 4 { // the third of B is over the per-principal ceiling, with the tenant at four of five
			_, err := w.store.Admit(ctx(t), req(u, n))
			var full *holds.CeilingFullError
			if !errors.As(err, &full) || full.Scope != hold.ScopePrincipal || full.Reason != hold.ReasonCeilingFull {
				t.Fatalf("third hold of one principal: %v, want the per-principal ceiling (%s)", err, hold.ReasonCeilingFull)
			}
			continue
		}
		if _, err := w.store.Admit(ctx(t), req(u, n)); err != nil {
			t.Fatalf("hold %d: %v", n, err)
		}
	}
	if _, err := w.store.Admit(ctx(t), req("usr_01J9X3ABCDEFGHJKMNPQRSTVWZ", 9)); err != nil {
		t.Fatalf("a fifth hold of the tenant: %v", err)
	}
	_, err := w.store.Admit(ctx(t), req("usr_01J9X3ABCDEFGHJKMNPQRSTVW2", 10))
	var full *holds.CeilingFullError
	if !errors.As(err, &full) || full.Scope != hold.ScopeTenant {
		t.Fatalf("a sixth hold of the tenant: %v, want the tenant ceiling", err)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_event WHERE event_type = 'ACTION_HELD'`).Scan(&n); err != nil || n != 5 {
		t.Errorf("%d ACTION_HELD events (%v), want 5: a refused hold writes nothing", n, err)
	}
}

// Simultaneous asks never exceed a ceiling (the ceiling is taken under a lock on the tenant).
func TestSimultaneousHoldsNeverExceedTheTenantCeiling(t *testing.T) {
	w := newWorld(t, hold.Limits{PerTenant: 3, PerPrincipal: 20, MaxAge: time.Hour}, 10)
	var wg sync.WaitGroup
	errs := make([]error, 12)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = w.store.Admit(ctx(t), req(userA, i))
		}()
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		var full *holds.CeilingFullError
		switch {
		case e == nil:
			ok++
		case !errors.As(e, &full):
			t.Fatalf("unexpected error %v", e)
		}
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_event WHERE event_type = 'ACTION_HELD'`).Scan(&n); err != nil || n != 3 || ok != 3 {
		t.Errorf("%d admitted, %d events (%v), want 3 of 12", ok, n, err)
	}
}

// O4: the same proposal asked again is the one hold.
func TestAProposalIsHeldOnce(t *testing.T) {
	w := newWorld(t, synth, 10)
	first, err := w.store.Admit(ctx(t), req(userA, 1))
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.store.Admit(ctx(t), req(userA, 1))
	if err != nil || again.EventID != first.EventID || !again.Already {
		t.Fatalf("again: %+v %v; want the same hold, marked as already held", again, err)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_event`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d events (%v), want 1", n, err)
	}
}

// R20: the operator's list is paged with a cursor; a page is the configured size, the cursor leads to the next page, and a hold that is closed is not listed.
func TestTheOpenHoldsArePagedByACursor(t *testing.T) {
	w := newWorld(t, hold.Limits{PerTenant: 50, PerPrincipal: 50, MaxAge: time.Hour}, 3)
	var held []holds.Held
	for i := 0; i < 7; i++ {
		h, err := w.store.Admit(ctx(t), req(userA, i))
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, h)
	}
	// At the age of the holds they are all expired, and none is listed.
	w.at(held[1].ExpiresAt)
	if n, err := w.store.ExpireDue(ctx(t)); err != nil || n != 7 {
		t.Fatalf("expire: %d %v, want all 7 (all past their age at this instant)", n, err)
	}
	p, err := w.store.List(ctx(t), 0)
	if err != nil || len(p.Items) != 0 || p.More {
		t.Fatalf("after expiry the list is %+v %v, want empty", p, err)
	}
}

func TestThePagesCoverTheOpenHoldsOnceEach(t *testing.T) {
	w := newWorld(t, hold.Limits{PerTenant: 50, PerPrincipal: 50, MaxAge: time.Hour}, 3)
	want := map[string]bool{}
	for i := 0; i < 8; i++ {
		h, err := w.store.Admit(ctx(t), req(userA, i))
		if err != nil {
			t.Fatal(err)
		}
		want[h.EventID] = true
	}
	seen := map[string]bool{}
	cursor, pages := int64(0), 0
	for {
		p, err := w.store.List(ctx(t), cursor)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		if len(p.Items) > 3 {
			t.Fatalf("a page of %d, the page size is 3", len(p.Items))
		}
		for _, it := range p.Items {
			if seen[it.EventID] {
				t.Errorf("%s listed twice", it.EventID)
			}
			seen[it.EventID] = true
			if it.PrincipalID != userA || it.Reason != "AWAITING_AUTHENTICATED_CONFIRMATION" || it.ProposalID == "" {
				t.Errorf("item %+v", it)
			}
		}
		if !p.More {
			break
		}
		cursor = p.Next
		if pages > 10 {
			t.Fatal("the cursor does not advance")
		}
	}
	if pages != 3 || len(seen) != len(want) {
		t.Errorf("%d pages, %d holds listed, want 3 pages and %d holds", pages, len(seen), len(want))
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s was never listed", id)
		}
	}
	if _, err := w.store.List(ctx(t), -1); err == nil {
		t.Error("a negative cursor was accepted")
	}
}

// R16: HOLD_EXPIRED is written by Trust for a hold at its maximum age, names the hold it closes, closes it once however often the sweep runs, and frees its place under the ceiling.
func TestAHoldThatOutlivesItsAgeIsExpiredOnceAndFreesItsPlace(t *testing.T) {
	w := newWorld(t, hold.Limits{PerTenant: 1, PerPrincipal: 1, MaxAge: 10 * time.Minute}, 10)
	h, err := w.store.Admit(ctx(t), req(userA, 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.Admit(ctx(t), req(userA, 2)); err == nil {
		t.Fatal("a second hold was admitted over a ceiling of one")
	}
	w.at(epoch.Add(9 * time.Minute))
	if n, err := w.store.ExpireDue(ctx(t)); err != nil || n != 0 {
		t.Fatalf("before its age: %d %v, want 0", n, err)
	}
	w.at(epoch.Add(10 * time.Minute))
	for i := 0; i < 2; i++ {
		n, err := w.store.ExpireDue(ctx(t))
		if err != nil || (i == 0 && n != 1) || (i == 1 && n != 0) {
			t.Fatalf("sweep %d: %d %v", i, n, err)
		}
	}
	rows, err := chain.ReadTenantChain(ctx(t), w.admin, tenant)
	if err != nil || len(rows) != 2 || rows[1].EventType != "HOLD_EXPIRED" || rows[1].SchemaVersion != "8.0" || rows[1].WrittenBy != "core-trust" {
		t.Fatalf("the Record holds %d events (%v), want the hold and its expiry", len(rows), err)
	}
	if _, err := w.store.Admit(ctx(t), req(userA, 3)); err != nil {
		t.Errorf("after the expiry the place is free: %v", err)
	}
	_ = h
}

// A closing event written by IO's release (HOLD_RELEASED) closes a hold in the counts and the list as well.
func TestAReleasedHoldIsNoLongerOpen(t *testing.T) {
	w := newWorld(t, synth, 10)
	h, err := w.store.Admit(ctx(t), req(userA, 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.Admit(ctx(t), req(userA, 2)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.Admit(ctx(t), req(userA, 3)); err == nil {
		t.Fatal("a third hold of one principal was admitted over two")
	}
	w.closeWith(t, "HOLD_RELEASED", h)
	if _, err := w.store.Admit(ctx(t), req(userA, 3)); err != nil {
		t.Errorf("after the release the place is free: %v", err)
	}
	p, err := w.store.List(ctx(t), 0)
	if err != nil || len(p.Items) != 2 {
		t.Errorf("the list holds %d (%v), want 2 open holds", len(p.Items), err)
	}
}

// closeWith writes a closing event as Trust's release (IO) would: the event type names the hold it closes in held_event_id.
func (w *world) closeWith(t *testing.T, eventType string, h holds.Held) {
	t.Helper()
	tx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := w.appender.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: "corr_ABC123", WrittenBy: "core-trust", Actor: "core-trust", EventType: eventType, SchemaVersion: "8.0",
		ObjectRef: h.ProposalID, Payload: map[string]any{"proposal_id": h.ProposalID, "held_event_id": h.EventID}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}

// at moves the SYNTHETIC clock forward to x.
func (w *world) at(x time.Time) { w.clk.Advance(x.Sub(w.clk.Now())) }

// rebuild makes the store again with the event cap of w.events.
func (w *world) rebuild(t *testing.T) {
	t.Helper()
	w.cfg.Events = w.events
	s, err := holds.New(w.cfg)
	if err != nil {
		t.Fatal(err)
	}
	w.store = s
}

// addEvent writes one more event on the hold's proposal, as the operator's decision input would.
func (w *world) addEvent(t *testing.T, h holds.Held, eventType string) {
	t.Helper()
	tx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := w.appender.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: "corr_ABC123", WrittenBy: "core-trust", Actor: "core-trust", EventType: eventType, SchemaVersion: "8.0",
		ObjectRef: h.ProposalID, Payload: map[string]any{"proposal_id": h.ProposalID}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}
