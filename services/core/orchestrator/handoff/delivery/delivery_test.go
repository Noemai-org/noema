package delivery_test

// EXE-18 (REQ-TRU-010, REQ-EXE-006, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-07, INV-12, INV-30; A1852, A1855, A1869, A1881; EC-E09, EC-E16): a handoff goes to its connector once, on a real PostgreSQL
// with every migration. All data is SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/delivery"
)

func TestAHandoffIsAskedForSentAndVerifiedOnce(t *testing.T) {
	w := newWorld(t)
	w.escalating(tenantA, "one1", w.setting(tenantA, connector, 0), "GOVERNED")
	x := w.target()
	c := w.courier(tenantA, x)
	if rep := round(t, c, tenantA); rep != (delivery.Report{Asked: 1, Executed: 1}) || x.messages() != 1 {
		t.Fatalf("round 1: %+v with %d messages", rep, x.messages())
	}
	for range 2 { // the settle window is open: nothing is guessed and nothing is sent
		if rep := round(t, c, tenantA); rep != (delivery.Report{Verified: 1}) {
			t.Fatalf("while the window is open: %+v", rep)
		}
	}
	x.verdict = "ACHIEVED"
	round(t, c, tenantA)
	if rep := round(t, c, tenantA); rep != (delivery.Report{}) || x.messages() != 1 || x.asked != 1 {
		t.Fatalf("after the verdict: %+v, %d messages, asked %d times", rep, x.messages(), x.asked)
	}
	if s, n := w.alerts("hof_one1"); s != "" || n != 0 {
		t.Fatalf("a delivered handoff raised %q (%d events)", s, n)
	}
}

// A1881: the reply was lost, or the process died after the send. The attempt is given a receipt that says that nothing is known, only once the grant can no longer be in flight, and nothing is sent again.
func TestACrashAfterTheSendNeverSendsASecondMessage(t *testing.T) {
	for verdict, want := range map[string]delivery.Status{"UNKNOWN": delivery.Unknown, "NOT_ACHIEVED": delivery.Failed, "ACHIEVED": ""} {
		t.Run(verdict, func(t *testing.T) {
			w := newWorld(t)
			w.escalating(tenantA, "two2", w.setting(tenantA, connector, 0), "")
			x := w.target()
			x.crash = true
			if _, err := w.courier(tenantA, x).SweepDue(ctx(t), tenantA, 10); err == nil {
				t.Fatal("the crash was not reported")
			}
			c := w.courier(tenantA, x) // a second start
			if rep := round(t, c, tenantA); rep != (delivery.Report{}) {
				t.Fatalf("while the grant may be in flight: %+v", rep)
			}
			w.clk.Advance(time.Hour)
			if rep := round(t, c, tenantA); rep != (delivery.Report{Recovered: 1}) {
				t.Fatalf("once it cannot be: %+v", rep)
			}
			x.verdict = verdict
			round(t, c, tenantA)
			for range 3 {
				round(t, c, tenantA)
			}
			s, n := w.alerts("hof_two2")
			if x.messages() != 1 || x.asked != 1 || s != string(want) || (n == 1) != (want != "") {
				t.Fatalf("%d messages, asked %d times, alert %q with %d events; want one message and %q", x.messages(), x.asked, s, n, want)
			}
		})
	}
}

// A2209 (A1881): the grant was spent and Execution holds no attempt that a receipt could be stored for. Nothing will ever say more, so the delivery ends as UNKNOWN and a person is told, once; it is never sent again.
func TestASpentGrantWithNoAttemptToRecoverEndsWithOneAlert(t *testing.T) {
	for name, c := range map[string]struct {
		set    func(*target)
		want   delivery.Status
		failed bool
	}{
		"no attempt":                        {set: func(x *target) { x.lost = true }, want: delivery.Unknown},
		"Execution cannot say":              {set: func(x *target) { x.lost, x.err = true, errors.New("synthetic: no answer") }, failed: true},
		"another writer stored the receipt": {set: func(x *target) { x.late = true }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			ref := w.escalating(tenantA, "lost1", w.setting(tenantA, connector, 0), "")
			x := w.target()
			x.crash = true
			courier := w.courier(tenantA, x)
			if _, err := courier.SweepDue(ctx(t), tenantA, 10); err == nil {
				t.Fatal("the crash was not reported")
			}
			w.clk.Advance(time.Hour)
			c.set(x)
			for range 4 {
				if _, err := courier.SweepDue(ctx(t), tenantA, 10); (err != nil) != c.failed {
					t.Fatalf("round: %v", err)
				}
			}
			events := 0
			if c.want != "" {
				events = 1
			}
			if s, n := w.alerts(ref); s != string(c.want) || n != events || x.messages() != 1 {
				t.Fatalf("alert %q with %d events and %d messages; want %q, %d and one", s, n, x.messages(), c.want, events)
			}
		})
	}
}

// Two workers may each be given a grant. The first stored one is the only one that is ever spent.
func TestTwoWorkersSendOneMessage(t *testing.T) {
	w := newWorld(t)
	const handoffs, workers = 3, 4
	v := w.setting(tenantA, connector, 0)
	for i := range handoffs {
		w.escalating(tenantA, fmt.Sprintf("race%d", i), v, "GOVERNED")
	}
	x := w.target()
	var wg sync.WaitGroup
	for range workers {
		c := w.courier(tenantA, x)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 2 {
				if _, err := c.SweepDue(ctx(t), tenantA, 10); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if x.messages() != handoffs || w.count(`SELECT count(*) FROM handoff_delivery`) != handoffs {
		t.Fatalf("%d messages for %d handoffs", x.messages(), handoffs)
	}
}

func TestADeliveryThatEndsWithoutProofRaisesOneAlert(t *testing.T) {
	cases := map[string]struct {
		set    func(*target)
		choice string
		mode   string
		want   delivery.Status
		sent   int
	}{
		"Trust refuses":                 {set: func(x *target) { x.ended = delivery.Failed }, want: delivery.Failed},
		"Trust says writes are stopped": {set: func(x *target) { x.ended = delivery.Held }, want: delivery.Held},
		"the kill switch at the send":   {set: func(x *target) { x.void = "WRITES_DISABLED" }, want: delivery.Held},
		"Execution refuses":             {set: func(x *target) { x.void = "STATE_CHANGED" }, want: delivery.Failed},
		"nobody knows":                  {set: func(x *target) { x.verdict = "UNKNOWN" }, want: delivery.Unknown, sent: 1},
		"it is not there":               {set: func(x *target) { x.verdict = "NOT_ACHIEVED" }, want: delivery.Failed, sent: 1},
		"no setting":                    {set: func(*target) {}, choice: "none", want: delivery.NotConfigured},
		"the capability is off":         {set: func(*target) {}, mode: "OFF", want: delivery.NotConfigured},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			var v int64
			if c.choice == "" {
				v = w.setting(tenantA, connector, 0)
			}
			ref := w.escalating(tenantA, "end1", v, c.mode)
			x := w.target()
			c.set(x)
			courier := w.courier(tenantA, x)
			for range 4 {
				round(t, courier, tenantA)
			}
			// Whatever stopped it is over: the machine still sends nothing by itself.
			x.void, x.ended = "", ""
			for range 3 {
				round(t, courier, tenantA)
			}
			if s, n := w.alerts(ref); s != string(c.want) || n != 1 || x.messages() != c.sent {
				t.Fatalf("alert %q with %d events and %d messages; want %q, one and %d", s, n, x.messages(), c.want, c.sent)
			}
		})
	}
}

func TestTheAlertIsTheContractsAndSaysWhichHandoff(t *testing.T) {
	w := newWorld(t)
	ref := w.escalating(tenantA, "say1", 0, "")
	round(t, w.courier(tenantA, w.target()), tenantA)
	var payload, writer, corr, version string
	var same bool
	if err := w.admin.QueryRow(ctx(t), `SELECT e.payload::text, e.written_by, e.correlation_id, e.schema_version, e.at = a.raised_at FROM record_event e JOIN handoff_alert a ON a.event_id = e.event_id WHERE a.handoff_ref = $1`, ref).
		Scan(&payload, &writer, &corr, &version, &same); err != nil {
		t.Fatal(err)
	}
	var p contracts.HandoffAlertPayloadV1
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		t.Fatalf("the payload is not the contract's: %v\n%s", err, payload)
	}
	if want, _ := contracts.EventMinor("OPS_ALERT_RAISED"); p.HandoffRef != ref || p.InvestigationId != "inv_say1" || p.Status != "NOT_CONFIGURED" || writer != "core-workflows" || corr != "corr_say1" || version != want || !same {
		t.Fatalf("%s by %s of %s, version %s, same time %v", payload, writer, corr, version, same)
	}
}

// A1855, A1879: a SHADOW item is only marked, and a console item waits for its operator. Neither is asked for, sent or alerted.
func TestShadowAndConsoleHandoffsAreLeftAlone(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	w.escalating(tenantA, "sha1", v, "SHADOW")
	w.escalating(tenantA, "con1", w.setting(tenantA, console, v), "GOVERNED")
	w.escalating(tenantA, "don1", v, "GOVERNED")
	w.state(tenantA, "don1", "COMPLETED") // no longer waiting
	x := w.target()
	if rep := round(t, w.courier(tenantA, x), tenantA); rep != (delivery.Report{}) || x.asked != 0 || w.count(`SELECT count(*) FROM handoff_alert`) != 0 {
		t.Fatalf("%+v, asked %d times", rep, x.asked)
	}
}

// The setting a handoff is bound to is the one that counts, not the one in force now (A1867).
func TestTheHandoffsOwnSettingDecides(t *testing.T) {
	w := newWorld(t)
	first := w.setting(tenantA, console, 0)
	w.escalating(tenantA, "old1", first, "GOVERNED")
	w.setting(tenantA, connector, first)
	x := w.target()
	if rep := round(t, w.courier(tenantA, x), tenantA); rep != (delivery.Report{}) || x.asked != 0 {
		t.Fatalf("a console handoff was sent after the setting changed: %+v", rep)
	}
}

func TestOneTenantsHandoffIsNeverAnothers(t *testing.T) {
	w := newWorld(t)
	w.escalating(tenantA, "ten1", w.setting(tenantA, connector, 0), "GOVERNED")
	x := w.target()
	if rep := round(t, w.courier(tenantB, x), tenantB); rep != (delivery.Report{}) {
		t.Fatalf("tenant B's worker did %+v", rep)
	}
	if rep, err := w.courier(tenantB, x).SweepDue(ctx(t), tenantA, 10); rep != (delivery.Report{}) || err != nil || x.asked != 0 {
		t.Fatalf("tenant B's login asked for tenant A: %+v, %v", rep, err)
	}
	d, g := w.granted(tenantA, "ten1")
	if got, err := w.store(tenantB).Choose(ctx(t), tenantA, "hof_ten1", d, g); err == nil {
		t.Errorf("tenant B stored a grant of tenant A: %q", got)
	}
	if _, err := w.store(tenantB).Choose(ctx(t), tenantB, "hof_ten1", d, g); err == nil {
		t.Error("tenant B stored tenant A's grant as its own")
	}
	if _, err := w.store(tenantB).End(ctx(t), delivery.Handoff{TenantID: tenantB, InvestigationID: "inv_ten1", CorrelationID: "corr_ten1", Ref: "hof_ten1"}, delivery.Failed); err == nil {
		t.Error("tenant B raised an alert about tenant A's handoff")
	}
}

// Only a grant that Trust issued for this very handoff can be stored, and no row is ever changed.
func TestTheDatabaseHoldsTheRowsToTheRecord(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	w.escalating(tenantA, "aa1", v, "GOVERNED")
	w.escalating(tenantA, "bb1", v, "GOVERNED")
	d, g := w.granted(tenantA, "aa1")
	other, _ := w.granted(tenantA, "aa1")
	s := w.store(tenantA)
	for name, c := range map[string][3]string{"another handoff": {"hof_bb1", d, g}, "another decision's grant": {"hof_aa1", other, g}, "the disposition itself": {"hof_aa1", "dec_aa1", g}, "no grant of Trust": {"hof_aa1", d, "grt_invented1"}} {
		if got, err := s.Choose(ctx(t), tenantA, c[0], c[1], c[2]); err == nil {
			t.Errorf("%s: stored %q", name, got)
		}
	}
	if got, err := s.Choose(ctx(t), tenantA, "hof_aa1", d, g); err != nil || got != g {
		t.Fatalf("%q, %v", got, err)
	}
	pool := w.logins["core-workflows "+tenantA]
	event := w.say(tenantA, "core-workflows", "corr_aa1", "OPS_ALERT_RAISED", "hof_aa1", map[string]any{"handoff_ref": "hof_aa1", "status": "UNKNOWN"})
	for name, q := range map[string]string{
		"another status than the event's": `INSERT INTO handoff_alert (tenant_id, handoff_ref, status, event_id) VALUES ('ten_aa', 'hof_aa1', 'FAILED', '` + event + `')`,
		"another handoff's event":         `INSERT INTO handoff_alert (tenant_id, handoff_ref, status, event_id) VALUES ('ten_aa', 'hof_bb1', 'UNKNOWN', '` + event + `')`,
		"no event":                        `INSERT INTO handoff_alert (tenant_id, handoff_ref, status, event_id) VALUES ('ten_aa', 'hof_bb1', 'UNKNOWN', 'recev_none1')`,
	} {
		if err := w.tx(pool, func(tx pgx.Tx) error { _, err := tx.Exec(ctx(t), q); return err }); err == nil {
			t.Errorf("%s: stored", name)
		}
	}
	if err := w.tx(pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx(t), `INSERT INTO handoff_alert (tenant_id, handoff_ref, status, event_id) VALUES ('ten_aa', 'hof_aa1', 'UNKNOWN', $1)`, event)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"handoff_delivery", "handoff_alert"} {
		for _, q := range []string{`UPDATE ` + table + ` SET handoff_ref = 'hof_zz9'`, `DELETE FROM ` + table, `TRUNCATE ` + table} {
			if _, err := w.admin.Exec(ctx(t), q); err == nil {
				t.Errorf("%s was allowed", q)
			}
		}
	}
}

// A choice and an end exclude each other: a worker that was refused never says "not sent" once another worker holds a grant, and no grant is stored once the end was told.
func TestAGrantAndAnEndExcludeEachOther(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	s := w.store(tenantA)
	w.escalating(tenantA, "gr1", v, "")
	d, g := w.granted(tenantA, "gr1")
	h := delivery.Handoff{TenantID: tenantA, InvestigationID: "inv_gr1", CorrelationID: "corr_gr1", Ref: "hof_gr1"}
	if _, err := s.Choose(ctx(t), tenantA, h.Ref, d, g); err != nil {
		t.Fatal(err)
	}
	if raised, err := s.End(ctx(t), h, delivery.Failed); raised || err != nil {
		t.Errorf("the end of a handoff that has a grant: %v, %v", raised, err)
	}
	h.GrantID = g
	if raised, err := s.End(ctx(t), h, delivery.Unknown); !raised || err != nil {
		t.Errorf("the end of its grant: %v, %v", raised, err)
	}
	if raised, err := s.End(ctx(t), h, delivery.Unknown); raised || err != nil {
		t.Errorf("a second end: %v, %v", raised, err)
	}
	w.escalating(tenantA, "gr2", v, "")
	d, g = w.granted(tenantA, "gr2")
	if _, err := s.End(ctx(t), delivery.Handoff{TenantID: tenantA, InvestigationID: "inv_gr2", CorrelationID: "corr_gr2", Ref: "hof_gr2"}, delivery.Held); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Choose(ctx(t), tenantA, "hof_gr2", d, g); err != nil || got != "" {
		t.Errorf("a grant after the end: %q, %v", got, err)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED'`); n != 2 {
		t.Errorf("%d alert events, want 2", n)
	}
}

// EC-E16: with no Record event there is no alert row, and the next round raises it.
func TestAnAlertThatCannotBeRecordedIsNotStored(t *testing.T) {
	w := newWorld(t)
	ref := w.escalating(tenantA, "rec1", 0, "")
	c := w.courier(tenantA, w.target())
	w.ids.fail = true
	if _, err := c.SweepDue(ctx(t), tenantA, 10); err == nil {
		t.Fatal("the failure was not reported")
	}
	if s, n := w.alerts(ref); s != "" || n != 0 {
		t.Fatalf("stored %q with %d events", s, n)
	}
	w.ids.fail = false
	round(t, c, tenantA)
	if s, n := w.alerts(ref); s != "NOT_CONFIGURED" || n != 1 {
		t.Fatalf("stored %q with %d events", s, n)
	}
}

// A handoff that fails each time never keeps the others waiting, however short the page is.
func TestAFailingHandoffDoesNotHoldThePage(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	for _, s := range []string{"pg1", "pg2", "pg3"} {
		w.escalating(tenantA, s, v, "")
	}
	x := w.target()
	x.err = errors.New("synthetic: Trust cannot answer")
	c := w.courier(tenantA, x)
	for range 4 { // three pages of one, then the empty one that starts again
		if _, err := c.SweepDue(ctx(t), tenantA, 1); err != nil && x.asked == 0 {
			t.Fatal(err)
		}
	}
	if x.asked != 3 {
		t.Fatalf("asked %d times in the first pass, want once for each of three", x.asked)
	}
	x.err = nil
	for range 4 {
		if _, err := c.SweepDue(ctx(t), tenantA, 1); err != nil {
			t.Fatal(err)
		}
	}
	if x.messages() != 3 {
		t.Fatalf("%d messages, want 3", x.messages())
	}
}

func TestACourierWithoutAPartDoesNothing(t *testing.T) {
	w := newWorld(t)
	x := w.target()
	for name, spoil := range map[string]func(*delivery.Courier){
		"store": func(c *delivery.Courier) { c.Store = nil }, "login": func(c *delivery.Courier) { c.Store.Pool = nil }, "record": func(c *delivery.Courier) { c.Store.Rec = nil },
		"rollback": func(c *delivery.Courier) { c.Store.RollbackTimeout = 0 }, "trust": func(c *delivery.Courier) { c.Trust = nil }, "execution": func(c *delivery.Courier) { c.Execution = nil },
		"outcome": func(c *delivery.Courier) { c.Outcome = nil }, "clock": func(c *delivery.Courier) { c.Clock = nil },
	} {
		c := w.courier(tenantA, x)
		spoil(c)
		if _, err := c.SweepDue(ctx(t), tenantA, 1); !errors.Is(err, delivery.ErrConfig) {
			t.Errorf("without its %s: %v", name, err)
		}
	}
	c := w.courier(tenantA, x)
	for name, err := range map[string]error{
		"no deadline": func() error { _, err := c.SweepDue(t.Context(), tenantA, 1); return err }(),
		"no tenant":   func() error { _, err := c.SweepDue(ctx(t), "", 1); return err }(),
		"no limit":    func() error { _, err := c.SweepDue(ctx(t), tenantA, 0); return err }(),
	} {
		if !errors.Is(err, delivery.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Another worker told the end of the handoff while Trust was deciding here: the grant that came back is never executed.
func TestAGrantThatComesAfterTheEndIsNotExecuted(t *testing.T) {
	w := newWorld(t)
	w.escalating(tenantA, "lat1", w.setting(tenantA, connector, 0), "")
	x := w.target()
	x.during = func(h delivery.Handoff) {
		if raised, err := w.store(tenantA).End(ctx(t), h, delivery.Held); !raised || err != nil {
			t.Errorf("the other worker's end: %v, %v", raised, err)
		}
	}
	if rep := round(t, w.courier(tenantA, x), tenantA); rep != (delivery.Report{Asked: 1}) || x.messages() != 0 {
		t.Fatalf("%+v with %d messages", rep, x.messages())
	}
	if due, err := w.store(tenantA).Due(ctx(t), tenantA, "", 10); err != nil || len(due) != 0 {
		t.Fatalf("a handoff whose delivery ended is due again: %+v, %v", due, err)
	}
}

// The verdict that counts is the one of the receipt of the handoff's own grant. The correlation may hold others.
func TestAnotherReceiptsVerdictSaysNothingOfTheHandoff(t *testing.T) {
	w := newWorld(t)
	ref := w.escalating(tenantA, "ver1", w.setting(tenantA, connector, 0), "")
	x := w.target()
	c := w.courier(tenantA, x)
	round(t, c, tenantA)
	w.say(tenantA, "core-outcome", "corr_ver1", "VERDICT", "ver_other1", map[string]any{"verdict": map[string]any{"receipt_id": "rcp_other1", "verdict": "NOT_ACHIEVED"}})
	if rep := round(t, c, tenantA); rep != (delivery.Report{Verified: 1}) {
		t.Fatalf("%+v, want its own write to be verified", rep)
	}
	if s, n := w.alerts(ref); s != "" || n != 0 {
		t.Fatalf("raised %q", s)
	}
}

// The database refuses an alert about a SHADOW item, and one whose event is about another handoff of the same matter.
func TestTheDatabaseRefusesAnAlertAboutAnotherHandoff(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, connector, 0)
	w.escalating(tenantA, "sh1", v, "SHADOW")
	if _, err := w.store(tenantA).End(ctx(t), delivery.Handoff{TenantID: tenantA, InvestigationID: "inv_sh1", CorrelationID: "corr_sh1", Ref: "hof_sh1"}, delivery.Failed); err == nil {
		t.Error("an alert about a SHADOW item was stored")
	}
	w.escalating(tenantA, "sm1", v, "")
	w.say(tenantA, "core-trust", "corr_sm1", "DECISION_MADE", "dec_sm2", map[string]any{"decision_id": "dec_sm2", "decision_outcome": "ESCALATE"})
	for name, e := range map[string][2]string{"the event's object": {"hof_sm2", "hof_sm1"}, "the event's payload": {"hof_sm1", "hof_sm2"}} {
		event := w.say(tenantA, "core-workflows", "corr_sm1", "OPS_ALERT_RAISED", e[0], map[string]any{"handoff_ref": e[1], "status": "FAILED"})
		if err := w.tx(w.logins["core-workflows "+tenantA], func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx(t), `INSERT INTO handoff_alert (tenant_id, handoff_ref, status, event_id) VALUES ('ten_aa', 'hof_sm1', 'FAILED', $1)`, event)
			return err
		}); err == nil {
			t.Errorf("%s names another handoff and the alert was stored", name)
		}
	}
}
