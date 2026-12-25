package delivery_test

// EXE-18 (REQ-TRU-010, REQ-UI-003, REQ-SEC-004; INV-04, INV-12, AGENT-13, AGENT-21; A1855, A1875, A1879, A1881, A1891): what the console reads of a tenant's handoffs, on a real PostgreSQL with every
// migration. All data is SYNTHETIC (AGENT-25).

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/delivery"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
)

func (w *world) list(tenant string, unopened bool, before int64, size int) delivery.Page {
	w.t.Helper()
	p, err := delivery.List(ctx(w.t), w.logins["admin "+tenant], w.clk, unopened, before, size)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// row is the one row of the handoff in the tenant's whole list.
func (w *world) row(tenant, ref string) delivery.Row {
	w.t.Helper()
	for _, r := range w.list(tenant, false, 0, 100).Rows {
		if r.Ref == ref {
			return r
		}
	}
	w.t.Fatalf("the list has no %s", ref)
	return delivery.Row{}
}

func (w *world) open(tenant, ref string) {
	w.t.Helper()
	if err := w.tx(w.logins["admin "+tenant], func(tx pgx.Tx) error {
		_, _, err := (&openstore.Store{Appender: w.rec}).Open(ctx(w.t), tx, tenant, operator, ref)
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) is(ref string, want delivery.Status, at time.Time) {
	w.t.Helper()
	if r := w.row(tenantA, ref); r.Status != want || !r.ChangedAt.Equal(at) {
		w.t.Errorf("%s shows %s since %v; want %s since %v", ref, r.Status, r.ChangedAt, want, at)
	}
}

func TestTheListSaysWhatTheRecordSaysOfAHandoff(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	made := w.clk.Now()
	w.escalating(tenantA, "a1", v, "GOVERNED")
	w.clk.Advance(time.Minute)
	w.exec(`WITH off AS (SELECT set_config('session_replication_role', 'replica', true)) INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		SELECT $1, 'inv_b1', 'recev_b1', 'corr_b1', 'RECEIVED', 0, 'usr_100', 'ops', 'ses_b1' FROM off`, tenantA)
	w.say(tenantA, "core-trust", "corr_b1", "DECISION_MADE", "dec_b1", map[string]any{"decision_id": "dec_b1", "decision_outcome": "ESCALATE", "mode": "ASSISTED", "reason_codes": []string{"EVIDENCE_STALE", "OTHER"},
		"handoff":         map[string]any{"unresolved": "syn.cap.one", "target_masked": "syn.item:****8213", "evidence_ref": "ctx_01"},
		"handoff_setting": map[string]any{"capability_id": "", "config_version": v}})
	want := delivery.Row{Ref: "hof_b1", InvestigationID: "inv_b1", CreatedAt: w.clk.Now(), Mode: "ASSISTED", Reason: "EVIDENCE_STALE", Unresolved: "syn.cap.one", TargetMasked: "syn.item:****8213", EvidenceRef: "ctx_01",
		Destination: "CONNECTOR", Label: "Operations desk (SYNTHETIC)", Status: delivery.Sending, ChangedAt: w.clk.Now()}
	p := w.list(tenantA, true, 0, 10)
	if len(p.Rows) != 2 || p.Next != 0 || !reflect.DeepEqual(p.Rows[0], want) {
		t.Fatalf("%+v\nwant first %+v", p, want)
	}
	if o := p.Rows[1]; o.Ref != "hof_a1" || !o.CreatedAt.Equal(made) || o.TargetMasked != "" || o.Reason != "" || o.EvidenceRef != "" {
		t.Errorf("the older one: %+v; what its decision did not say is empty", o)
	}
}

// A step's own ESCALATE, an ALLOW and another writer's event are no handoffs.
func TestOnlyAnEscalateOfItsOwnIsListed(t *testing.T) {
	w := newWorld(t)
	w.escalating(tenantA, "own1", 0, "")
	w.granted(tenantA, "own1")
	w.say(tenantA, "core-trust", "corr_own1", "DECISION_MADE", "dec_step9", map[string]any{"decision_id": "dec_step9", "decision_outcome": "ESCALATE", "disposition_decision_id": "dec_own1"})
	if p := w.list(tenantA, false, 0, 10); len(p.Rows) != 1 || p.Rows[0].Ref != "hof_own1" {
		t.Fatalf("%+v; want hof_own1 alone", p.Rows)
	}
}

// Two investigations of one matter: the list names neither, because it cannot tell whose handoff it is.
func TestAHandoffOfTwoInvestigationsNamesNeither(t *testing.T) {
	w := newWorld(t)
	w.escalating(tenantA, "two1", 0, "")
	if got := w.row(tenantA, "hof_two1").InvestigationID; got != "inv_two1" {
		t.Fatalf("one investigation: %q, want it named", got)
	}
	w.exec(`WITH off AS (SELECT set_config('session_replication_role', 'replica', true)) INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		SELECT $1, 'inv_two2', 'recev_two2', 'corr_two1', 'RECEIVED', 0, 'usr_100', 'ops', 'ses_two2' FROM off`, tenantA)
	if got := w.row(tenantA, "hof_two1").InvestigationID; got != "" {
		t.Errorf("two investigations: %q is named, want none", got)
	}
}

// The console and the courier follow one rule: each row below is what the courier's own rounds left on the Record.
func TestTheStatusFollowsTheDelivery(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	ref := w.escalating(tenantA, "way1", v, "GOVERNED")
	w.is(ref, delivery.Sending, w.clk.Now())
	x := w.target()
	c := w.courier(tenantA, x)
	w.clk.Advance(time.Second)
	round(t, c, tenantA)
	sent := w.clk.Now()
	w.clk.Advance(time.Second)
	w.is(ref, delivery.Sending, sent) // an answer of the destination is not a proof (AGENT-21)
	x.verdict = "ACHIEVED"
	round(t, c, tenantA)
	w.is(ref, delivery.Sending, w.clk.Now()) // Outcome has not recorded the arrival yet
	at := w.clk.Now().Add(time.Second)
	w.exec(`ALTER TABLE handoff_verified DISABLE TRIGGER handoff_verified_bound`) // what the row must prove is tested with 0092; here it only stands
	w.exec(`INSERT INTO handoff_verified (tenant_id, handoff_ref, correlation_id, basis, verdict_event_id, verified_at) VALUES ($1, $2, 'corr_way1', 'DELIVERED', 'evt_synthetic', $3)`, tenantA, ref, at)
	w.is(ref, delivery.Delivered, at)
	if w.open(tenantA, ref); w.row(tenantA, ref).OpenedBy != operator || !w.row(tenantA, ref).OpenedAt.Equal(w.clk.Now()) {
		t.Errorf("%+v; the opening is a fact of its own", w.row(tenantA, ref))
	}
	w.is(ref, delivery.Delivered, at)
}

func TestAnEndShowsBeforeAndAfterItsAlert(t *testing.T) {
	for name, c := range map[string]struct {
		set     func(*target)
		before  delivery.Status
		want    delivery.Status
		choice  bool
		mode    string
		changes bool
	}{
		"Trust refuses":              {func(x *target) { x.ended = delivery.Failed }, delivery.Sending, delivery.Failed, true, "GOVERNED", true},
		"Execution refuses":          {func(x *target) { x.void = "STATE_CHANGED" }, delivery.Sending, delivery.Failed, true, "GOVERNED", true},
		"the kill switch at a send":  {func(x *target) { x.void = "WRITES_DISABLED" }, delivery.Sending, delivery.Held, true, "", true},
		"nobody knows":               {func(x *target) { x.verdict = "UNKNOWN" }, delivery.Sending, delivery.Unknown, true, "", true},
		"it is not there":            {func(x *target) { x.verdict = "NOT_ACHIEVED" }, delivery.Sending, delivery.Failed, true, "", true},
		"no setting":                 {func(*target) {}, delivery.NotConfigured, delivery.NotConfigured, false, "GOVERNED", false},
		"a setting and no send mode": {func(*target) {}, delivery.NotConfigured, delivery.NotConfigured, true, "READ", false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			var v int64
			if c.choice {
				v = w.setting(tenantA, connector, 0)
			}
			ref := w.escalating(tenantA, "end1", v, c.mode)
			since := func(at time.Time) time.Time {
				if c.changes {
					return at
				}
				return time.Time{}
			}
			w.is(ref, c.before, since(w.clk.Now()))
			x := w.target()
			c.set(x)
			courier := w.courier(tenantA, x)
			early := false
			for range 4 {
				w.clk.Advance(time.Second)
				round(t, courier, tenantA)
				s, _ := w.alerts(ref)
				if s == "" && w.row(tenantA, ref).Status == c.want {
					early = true // the console need not wait for the alert
				}
				if s != "" {
					break
				}
			}
			if ended := name != "Trust refuses" && c.changes; early != ended {
				t.Errorf("shown before the alert: %v, want %v", early, ended)
			}
			w.is(ref, c.want, since(w.clk.Now()))
			w.clk.Advance(time.Hour)
			w.is(ref, c.want, since(w.clk.Now().Add(-time.Hour)))
		})
	}
}

// A console-only handoff waits until an operator opens it, and nothing else ends that (A1879). A SHADOW one was never handed off, whatever its setting.
func TestConsoleAndShadowHandoffs(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, console, 0)
	only, dark := w.escalating(tenantA, "con1", v, "GOVERNED"), w.escalating(tenantA, "dark1", v, "SHADOW")
	made := w.clk.Now()
	w.clk.Advance(time.Minute)
	w.exec(`UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, tenantA) // stops sends, never the console
	w.is(only, delivery.WaitingToOpen, made)
	w.is(dark, delivery.NotSentShadow, time.Time{})
	w.open(tenantA, only)
	w.is(only, delivery.DeliveredOpened, w.clk.Now())
	if r := w.row(tenantA, dark); r.Mode != "SHADOW" || r.OpenedBy != "" {
		t.Errorf("%+v", r)
	}
}

// The kill switch holds what was not sent, and says since when. What was sent already is not held.
func TestTheKillSwitchShowsAsHeld(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	x := w.target()
	sent := w.escalating(tenantA, "sent1", v, "GOVERNED")
	round(t, w.courier(tenantA, x), tenantA)
	atSend := w.clk.Now()
	w.clk.Advance(time.Minute)
	held := w.escalating(tenantA, "held1", v, "GOVERNED")
	w.clk.Advance(time.Minute)
	w.say(tenantA, "admin", "corr_switch1", "KILL_SWITCH_CHANGED", tenantA, map[string]any{"kill_switch": true, "previous": false, "role": "admin"})
	w.exec(`UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, tenantA)
	stopped := w.clk.Now()
	w.clk.Advance(time.Minute)
	// neither a repeat nor a narrower brake is when the tenant's switch was turned on
	w.say(tenantA, "admin", "corr_switch1", "KILL_SWITCH_CHANGED", tenantA, map[string]any{"kill_switch": true, "previous": true, "role": "admin"})
	w.say(tenantA, "admin", "corr_switch1", "KILL_SWITCH_CHANGED", tenantA, map[string]any{"kill_switch": true, "previous": false, "role": "admin", "scope_kind": "CAPABILITY", "scope_key": "syn.cap.one"})
	w.is(held, delivery.Held, stopped)
	w.is(sent, delivery.Sending, atSend)
	after := w.escalating(tenantA, "after1", v, "GOVERNED")
	w.is(after, delivery.Held, w.clk.Now())
}

// Only the newest handoff of a matter is delivered, so an older one that did not arrive never shows as under way.
func TestAHandoffThatALaterOneReplacedIsNotUnderWay(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	again := func(suffix, next string) {
		w.say(tenantA, "core-trust", "corr_"+suffix, "DECISION_MADE", "dec_"+next, map[string]any{"decision_id": "dec_" + next, "decision_outcome": "ESCALATE", "handoff_setting": map[string]any{"capability_id": "", "config_version": v}})
	}
	x := w.target()
	x.crash = true
	gone := w.escalating(tenantA, "gone1", v, "GOVERNED")
	if _, err := w.courier(tenantA, x).SweepDue(ctx(t), tenantA, 10); err == nil {
		t.Fatal("the crash was not reported")
	}
	never := w.escalating(tenantA, "never1", v, "GOVERNED")
	at := w.clk.Now()
	w.clk.Advance(time.Second)
	again("gone1", "gone2")
	again("never1", "never2")
	w.is(gone, delivery.Unknown, at)
	w.is(never, delivery.Failed, at)
	w.is("hof_gone2", delivery.Sending, w.clk.Now())
}

// A later handoff does not turn a proof that is on its way into a doubt.
func TestAHandoffThatArrivedIsNotDoubtedWhenALaterOneFollows(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	x := w.target()
	x.verdict = "ACHIEVED"
	ref := w.escalating(tenantA, "there1", v, "GOVERNED")
	for range 2 { // the send, then the look for it
		round(t, w.courier(tenantA, x), tenantA)
	}
	at := w.clk.Now()
	w.clk.Advance(time.Second)
	w.say(tenantA, "core-trust", "corr_there1", "DECISION_MADE", "dec_there2", map[string]any{"decision_id": "dec_there2", "decision_outcome": "ESCALATE", "handoff_setting": map[string]any{"capability_id": "", "config_version": v}})
	w.is(ref, delivery.Sending, at)
}

// The list says what became of this message alone, under the choice this handoff was bound to.
func TestAHandoffShowsItsOwnVerdictAndTheSettingItWasBoundTo(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	ref := w.escalating(tenantA, "own1", v, "GOVERNED")
	round(t, w.courier(tenantA, w.target()), tenantA)
	sent, before := w.clk.Now(), w.row(tenantA, ref)
	w.clk.Advance(time.Second)
	w.say(tenantA, "core-outcome", "corr_own1", "VERDICT", "ver_other1", map[string]any{"verdict": map[string]any{"receipt_id": "rcp_other1", "verdict": "NOT_ACHIEVED"}})
	w.setting(tenantA, console, v)
	w.is(ref, delivery.Sending, sent)
	if n := len(w.list(tenantA, false, 0, 100).Rows); n != 1 {
		t.Errorf("the handoff is listed %d times", n)
	}
	if after := w.row(tenantA, ref); after.Destination != before.Destination || after.Label != before.Label {
		t.Errorf("a later choice changed what the handoff says: %+v, was %+v", after, before)
	}
}

func TestThePagesHoldEveryHandoffOnceNewestFirst(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, console, 0)
	var want []string
	for i := range 5 {
		want = append([]string{w.escalating(tenantA, fmt.Sprintf("p%d", i), v, "GOVERNED")}, want...)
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
	if got := walk(true); !reflect.DeepEqual(got, []string{"hof_p3", "hof_p2", "hof_p0"}) {
		t.Errorf("unopened %v", got)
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
		if _, err := delivery.List(ctx(t), w.logins["admin "+tenantA], w.clk, false, bad.before, bad.size); !errors.Is(err, delivery.ErrPage) {
			t.Errorf("%+v: %v, want ErrPage", bad, err)
		}
	}
	if _, err := delivery.List(ctx(t), w.logins["admin "+tenantA], nil, false, 0, 1); !errors.Is(err, delivery.ErrPage) {
		t.Errorf("no clock: %v", err)
	}
}

// A1891: loading, listing or prefetching writes nothing. One tenant's list holds nothing of another's, and a login of another power reads none.
func TestListingWritesNothingAndIsTheTenantsOwn(t *testing.T) {
	w := newWorld(t)
	w.escalating(tenantA, "mine1", w.setting(tenantA, console, 0), "GOVERNED")
	w.escalating(tenantB, "theirs1", w.setting(tenantB, connector, 0), "GOVERNED")
	state := func() int {
		return w.count(`SELECT (SELECT count(*) FROM record_event) + (SELECT count(*) FROM handoff_opened) + (SELECT count(*) FROM handoff_alert) + (SELECT count(*) FROM handoff_delivery)`)
	}
	before := state()
	for tenant, want := range map[string]string{tenantA: "hof_mine1", tenantB: "hof_theirs1"} {
		for range 3 {
			if p := w.list(tenant, true, 0, 10); len(p.Rows) != 1 || p.Rows[0].Ref != want {
				t.Fatalf("%s lists %+v, want %s alone", tenant, p.Rows, want)
			}
		}
	}
	if err := w.tx(w.logins["admin "+tenantA], func(tx pgx.Tx) error { // a read-only transaction is enough
		if _, err := tx.Exec(ctx(t), `SET TRANSACTION READ ONLY`); err != nil {
			return err
		}
		_, err := delivery.List(ctx(t), tx, w.clk, false, 0, 1)
		return err
	}); err != nil {
		t.Error(err)
	}
	if after := state(); after != before {
		t.Errorf("listing wrote %d rows", after-before)
	}
	for _, emitter := range []string{"core-trust", "core-execution", "core-outcome", "core-workflows"} {
		var pg *pgconn.PgError
		if _, err := delivery.List(ctx(t), w.logins[emitter+" "+tenantA], w.clk, false, 0, 1); !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("%s: %v, want 42501", emitter, err)
		}
	}
	for _, q := range []string{`SELECT 1 FROM handoff_alert`, `SELECT 1 FROM handoff_delivery`, `SELECT 1 FROM handoff_verified`} {
		var pg *pgconn.PgError
		if _, err := w.logins["admin "+tenantA].Exec(ctx(t), q); !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("%s: %v, want 42501: the console's login has the list and no table", q, err)
		}
	}
	for _, args := range []string{`NULL, NULL, 1`, `true, NULL, NULL`, `true, NULL, 0`} {
		var pg *pgconn.PgError
		if _, err := w.logins["admin "+tenantA].Exec(ctx(t), `SELECT * FROM handoff_list_t(`+args+`)`); !errors.As(err, &pg) || pg.Code != "22023" {
			t.Errorf("handoff_list_t(%s): %v, want 22023", args, err)
		}
	}
}
