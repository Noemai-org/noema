package outage_test

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/outage"
)

const tenantA, tenantB = "ten_synthaa", "ten_synthbb"

type summary struct {
	OutageID  string         `json:"outage_id"`
	StartedAt string         `json:"started_at"`
	EndedAt   string         `json:"ended_at"`
	Refused   map[string]int `json:"refused"`
}

func payloadOf(t *testing.T, raw *string) summary {
	t.Helper()
	if raw == nil {
		t.Fatal("the event has no stored payload")
	}
	var s summary
	if err := json.Unmarshal([]byte(*raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// A2133, REQ-AUD-001: after an outage, one summary event gives its start, its end and what was refused, by class and count, and nothing else.
func TestOneSummaryEventAfterRecoveryGivesStartEndAndWhatWasRefused(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	refuse(t, tr, tenantA, 2, signoutage.GrantIssuance)
	w.clk.Advance(90 * time.Second)
	refuse(t, tr, tenantA, 1, signoutage.ReceiptSigning)
	refuse(t, tr, tenantA, 3, signoutage.RecordAppendSigning)
	w.clk.Advance(5 * time.Minute)
	for _, c := range []signoutage.Class{signoutage.GrantIssuance, signoutage.ReceiptSigning, signoutage.RecordAppendSigning} {
		if err := tr.Recovered(ctx(t), tenantA, c); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 1 {
		t.Fatalf("Settle wrote %d events, error %v; want 1", n, err)
	}
	ev := tn.events(t)
	if len(ev) != 1 {
		t.Fatalf("%d summary events on the Record, want 1", len(ev))
	}
	if ev[0].SchemaVersion != "4.18" || ev[0].WrittenBy != emitter || ev[0].Actor != emitter {
		t.Errorf("the event is %s written by %s for %s", ev[0].SchemaVersion, ev[0].WrittenBy, ev[0].Actor)
	}
	p := payloadOf(t, ev[0].Payload)
	if p.OutageID != ev[0].ObjectRef {
		t.Errorf("outage_id %s is not the object_ref %s", p.OutageID, ev[0].ObjectRef)
	}
	if p.StartedAt != "2026-12-25T10:00:00.000Z" || p.EndedAt != "2026-12-25T10:06:30.000Z" {
		t.Errorf("start %s, end %s", p.StartedAt, p.EndedAt)
	}
	want := map[string]int{"GRANT_ISSUANCE": 2, "RECEIPT_SIGNING": 1, "RECORD_APPEND_SIGNING": 3}
	if len(p.Refused) != len(want) {
		t.Fatalf("refused %v, want %v", p.Refused, want)
	}
	for k, v := range want {
		if p.Refused[k] != v {
			t.Errorf("refused %s = %d, want %d", k, p.Refused[k], v)
		}
	}
}

// A2133: exactly one event for each outage: a second Settle, a second tracker (a restarted process) and two sweepers at once write none more.
func TestDoubleRecoveryAndTwoSweepersWriteOneEvent(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	refuse(t, tr, tenantA, 4, signoutage.GrantIssuance)
	w.clk.Advance(time.Minute)
	for i := 0; i < 2; i++ { // a double recovery: the second finds no open outage
		if err := tr.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	errs := []error{}
	for i := 0; i < 4; i++ {
		other := tn.tracker() // each sweeper is a process of its own
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := other.Settle(ctx(t), tenantA)
			mu.Lock()
			total += n
			if err != nil {
				errs = append(errs, err)
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(errs) != 0 || total != 1 {
		t.Fatalf("four sweepers wrote %d events (errors %v), want 1", total, errs)
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 0 {
		t.Fatalf("a later Settle wrote %d, error %v", n, err)
	}
	if got := len(tn.events(t)); got != 1 {
		t.Fatalf("%d events on the Record, want 1", got)
	}
}

// A2133: an outage that refused nothing has no event; an outage whose refused class has not signed again has none yet, and a signer that works does not end an outage of another signer.
func TestNoEventWhenNothingWasRefusedOrWhileAClassIsStillDown(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	if err := tr.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil { // a recovery with no outage
		t.Fatal(err)
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 0 || len(tn.events(t)) != 0 || tn.rows(t) != 0 {
		t.Fatalf("nothing was refused and Settle wrote %d (%v), rows %d", n, err, tn.rows(t))
	}
	refuse(t, tr, tenantA, 1, signoutage.GrantIssuance)
	refuse(t, tr, tenantA, 1, signoutage.ReceiptSigning)
	for _, c := range []signoutage.Class{signoutage.ReceiptSigning, signoutage.RecordAppendSigning, signoutage.DecisionRecordSigning} { // receipts work; the others never refused
		if err := tr.Recovered(ctx(t), tenantA, c); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 0 || len(tn.events(t)) != 0 {
		t.Fatalf("grant issuance is still down and Settle wrote %d (%v)", n, err)
	}
	refuse(t, tr, tenantA, 1, signoutage.ReceiptSigning) // refused again: its recovery is undone
	if err := tr.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil {
		t.Fatal(err)
	}
	if n, _ := tr.Settle(ctx(t), tenantA); n != 0 {
		t.Fatalf("receipts refused again and Settle wrote %d", n)
	}
	if err := tr.Recovered(ctx(t), tenantA, signoutage.ReceiptSigning); err != nil {
		t.Fatal(err)
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 1 {
		t.Fatalf("everything recovered and Settle wrote %d (%v)", n, err)
	}
	if p := payloadOf(t, tn.events(t)[0].Payload); p.Refused["GRANT_ISSUANCE"] != 1 || p.Refused["RECEIPT_SIGNING"] != 2 || len(p.Refused) != 2 {
		t.Errorf("refused %v", p.Refused)
	}
}

// A2133: a restart in the middle of an outage still ends it and writes the one summary: the counts are in the database, and a new process reads what the outage waits for.
func TestARestartMidOutageStillWritesOneSummary(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	refuse(t, tn.tracker(), tenantA, 5, signoutage.DecisionRecordSigning)
	w.clk.Advance(2 * time.Minute)
	restarted := tn.tracker() // a new process: it knows nothing but the database
	if err := restarted.Recovered(ctx(t), tenantA, signoutage.DecisionRecordSigning); err != nil {
		t.Fatal(err)
	}
	if n, err := restarted.Settle(ctx(t), tenantA); err != nil || n != 1 {
		t.Fatalf("Settle wrote %d (%v)", n, err)
	}
	p := payloadOf(t, tn.events(t)[0].Payload)
	if p.Refused["DECISION_RECORD_SIGNING"] != 5 || p.EndedAt != "2026-12-25T10:02:00.000Z" {
		t.Errorf("summary %+v", p)
	}
}

// REQ-SEC-004, INV-12: the tenant is the login's. A tracker of one tenant refuses to count or settle for another, and one tenant's outage is never on another's Record.
func TestWrongTenantIsRefusedAndTenantsAreKeptApart(t *testing.T) {
	w := newWorld(t)
	a, b := w.tenant(t, tenantA), w.tenant(t, tenantB)
	ta, tb := a.tracker(), b.tracker()
	if err := ta.Refused(ctx(t), tenantB, signoutage.GrantIssuance); !errors.Is(err, outage.ErrTenant) {
		t.Fatalf("a refusal counted for another tenant: %v", err)
	}
	if err := ta.Recovered(ctx(t), "ten_nothere", signoutage.GrantIssuance); !errors.Is(err, outage.ErrTenant) {
		t.Fatalf("a recovery for a tenant that is not the login's: %v", err)
	}
	if _, err := ta.Settle(ctx(t), "not a tenant"); !errors.Is(err, outage.ErrTenant) {
		t.Fatalf("a malformed tenant: %v", err)
	}
	if a.rows(t)+b.rows(t) != 0 {
		t.Fatal("a refused call left a row")
	}
	refuse(t, ta, tenantA, 1, signoutage.GrantIssuance)
	if err := ta.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil {
		t.Fatal(err)
	}
	if n, err := tb.Settle(ctx(t), tenantB); err != nil || n != 0 {
		t.Fatalf("tenant B settled %d (%v) for tenant A's outage", n, err)
	}
	if _, err := tb.Settle(ctx(t), tenantA); !errors.Is(err, outage.ErrTenant) && err == nil {
		t.Fatal("tenant B's login settled tenant A's outage")
	}
	if n, err := ta.Settle(ctx(t), tenantA); err != nil || n != 1 || len(b.events(t)) != 0 || len(a.events(t)) != 1 {
		t.Fatalf("A settled %d (%v); B has %d events", n, err, len(b.events(t)))
	}
}

// A class outside the closed set is never counted.
func TestAClassOutsideTheSetIsNeverCounted(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	for _, c := range []signoutage.Class{"", "KEY_SERVICE_DOWN", "grant_issuance"} {
		if err := tr.Refused(ctx(t), tenantA, c); !errors.Is(err, signoutage.ErrClass) {
			t.Errorf("class %q: %v", c, err)
		}
	}
	if tn.rows(t) != 0 {
		t.Fatal("an unknown class opened an outage")
	}
	if _, err := tn.w.admin.Exec(ctx(t), `SELECT 1`); err != nil {
		t.Fatal(err)
	}
}

// A clock that jumps back: the end would be before the start. The outage stays open, nothing is written, and once the clock is past the start the outage ends.
func TestAnEndBeforeTheStartIsRefusedAndTheOutageStaysOpen(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	refuse(t, tr, tenantA, 1, signoutage.ReceiptSigning)
	w.clk.Set(t0.Add(-time.Hour))
	if err := tr.Recovered(ctx(t), tenantA, signoutage.ReceiptSigning); !errors.Is(err, outage.ErrEndBeforeStart) {
		t.Fatalf("an end an hour before the start: %v", err)
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 0 || len(tn.events(t)) != 0 {
		t.Fatalf("an outage that has not ended was settled: %d, %v", n, err)
	}
	var ended *time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT ended_at FROM signing_outage WHERE tenant_id = $1`, tenantA).Scan(&ended); err != nil || ended != nil {
		t.Fatalf("the outage has an end: %v, %v", ended, err)
	}
	w.clk.Set(t0.Add(time.Minute))
	if err := tr.Recovered(ctx(t), tenantA, signoutage.ReceiptSigning); err != nil {
		t.Fatal(err)
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 1 {
		t.Fatalf("Settle wrote %d (%v)", n, err)
	}
}

// The database refuses what the writer would not: an end before the start, an ended outage reopened or recounted, a summarised outage changed, a delete.
func TestTheTableRefusesWhatTheWriterWouldNot(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	refuse(t, tr, tenantA, 2, signoutage.GrantIssuance)
	for name, stmt := range map[string]string{
		"an end before the start":  `UPDATE signing_outage SET ended_at = started_at - interval '1 second'`,
		"a count that shrinks":     `UPDATE signing_outage SET grant_issuance = 1`,
		"another start":            `UPDATE signing_outage SET started_at = started_at + interval '1 second'`,
		"a delete":                 `DELETE FROM signing_outage`,
		"a truncate":               `TRUNCATE signing_outage`,
		"a summary of an open one": `UPDATE signing_outage SET summary_event_id = 'recev_01HZZZZZZZZZZZZZZZZZZZZZZZ'`,
	} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	w.clk.Advance(time.Second)
	if err := tr.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE signing_outage SET ended_at = NULL`); err == nil {
		t.Error("an ended outage was reopened")
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE signing_outage SET grant_issuance = grant_issuance + 1`); err == nil {
		t.Error("an ended outage was recounted")
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE signing_outage SET summary_event_id = 'recev_01HZZZZZZZZZZZZZZZZZZZZZZZ'`); err == nil {
		t.Error("a summarised outage was changed")
	}
	if _, err := tn.exec.Exec(ctx(t), `SELECT count(*) FROM signing_outage`); err == nil {
		t.Error("a power login read the table directly: only the functions reach it")
	}
}

// The summary's append fails (the signing service is down, or a signature is a lie): nothing is written, the outage is kept with its counts, and the next Settle writes the one event.
func TestAFailedAppendLosesNothingAndIsRetried(t *testing.T) {
	for _, mode := range []string{"down", "lie"} {
		t.Run(mode, func(t *testing.T) {
			w := newWorld(t)
			tn := w.tenant(t, tenantA)
			tr := tn.tracker()
			refuse(t, tr, tenantA, 3, signoutage.RecordAppendSigning)
			if err := tr.Recovered(ctx(t), tenantA, signoutage.RecordAppendSigning); err != nil {
				t.Fatal(err)
			}
			if mode == "down" {
				w.signer.down.Store(true)
			} else {
				w.signer.lie.Store(true)
			}
			if n, err := tr.Settle(ctx(t), tenantA); err == nil || n != 0 {
				t.Fatalf("the append failed and Settle wrote %d, error %v", n, err)
			}
			if len(tn.events(t)) != 0 {
				t.Fatal("an event is on the Record although its append failed")
			}
			var counted int
			var summary *string
			if err := w.admin.QueryRow(ctx(t), `SELECT record_append_signing, summary_event_id FROM signing_outage`).Scan(&counted, &summary); err != nil || counted != 3 || summary != nil {
				t.Fatalf("the outage was not kept: %d, %v, %v", counted, summary, err)
			}
			w.signer.down.Store(false)
			w.signer.lie.Store(false)
			if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 1 {
				t.Fatalf("the retry wrote %d (%v)", n, err)
			}
			if len(tn.events(t)) != 1 {
				t.Fatal("not one event after the retry")
			}
		})
	}
}

// A crash at each step of Settle loses nothing and writes nothing twice.
func TestACrashAtEachStepOfSettleLosesNothingAndWritesOneEvent(t *testing.T) {
	for _, p := range []outage.Point{outage.PointAfterNext, outage.PointAfterAppend, outage.PointAfterMark} {
		t.Run(string(p), func(t *testing.T) {
			w := newWorld(t)
			tn := w.tenant(t, tenantA)
			tr := tn.tracker()
			refuse(t, tr, tenantA, 2, signoutage.GrantIssuance)
			if err := tr.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil {
				t.Fatal(err)
			}
			tr.Boundary = func(at outage.Point) error {
				if at == p {
					return outage.ErrCrash
				}
				return nil
			}
			if n, err := tr.Settle(ctx(t), tenantA); !errors.Is(err, outage.ErrCrash) || n != 0 {
				t.Fatalf("crash at %s: wrote %d, error %v", p, n, err)
			}
			if len(tn.events(t)) != 0 {
				t.Fatalf("an event survived a crash at %s", p)
			}
			tr.Boundary = nil
			if n, err := tn.tracker().Settle(ctx(t), tenantA); err != nil || n != 1 {
				t.Fatalf("after the crash: wrote %d (%v)", n, err)
			}
			if len(tn.events(t)) != 1 {
				t.Fatal("not one event after the crash and the retry")
			}
		})
	}
}

// The writers report through the port: a signing failure of the Record appender is counted, and the first success after it ends the outage; the provider's text is on no row and no event.
func TestTheAppenderReportsARefusedAppendAndItsRecovery(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	app := tn.appender(tr)
	w.signer.down.Store(true)
	for i := 0; i < 3; i++ {
		tx, err := tn.exec.Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		_, err = app.Append(ctx(t), tx, appendEvent())
		_ = tx.Rollback(ctx(t))
		if !errors.Is(err, errKeyService) {
			t.Fatalf("the append did not fail with the signing failure: %v", err)
		}
	}
	w.signer.down.Store(false)
	w.clk.Advance(time.Minute)
	tx, err := tn.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Append(ctx(t), tx, appendEvent()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 1 {
		t.Fatalf("Settle wrote %d (%v)", n, err)
	}
	ev := tn.events(t)
	if p := payloadOf(t, ev[0].Payload); len(p.Refused) != 1 || p.Refused["RECORD_APPEND_SIGNING"] != 3 {
		t.Errorf("refused %v", p.Refused)
	}
	if body := ev[0].Body; contains(body, errKeyService.Error()) || contains(*ev[0].Payload, "unavailable") {
		t.Error("the provider's text is on the Record")
	}
}

func TestATrackerWithoutItsSettingsRefusesToAct(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	for name, mutate := range map[string]func(*outage.Tracker){
		"no timeout": func(x *outage.Tracker) { x.Timeout = 0 }, "no pool": func(x *outage.Tracker) { x.Pool = nil }, "no emitter": func(x *outage.Tracker) { x.WrittenBy = "" },
		"no appender": func(x *outage.Tracker) { x.Rec = nil }, "no ids": func(x *outage.Tracker) { x.IDs = nil }, "no clock": func(x *outage.Tracker) { x.Clock = nil },
	} {
		tr := tn.tracker()
		mutate(tr)
		if err := tr.Refused(ctx(t), tenantA, signoutage.GrantIssuance); !errors.Is(err, outage.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if tn.rows(t) != 0 {
		t.Fatal("a tracker without its settings counted")
	}
}

// SEC-24 (SR2 on noema#1841; INV-07): a refusal of a class that lands while Recovered of the same class is between the database and the process's own memory is not forgotten. The database
// ended the first outage and the refusal opened a second; the process still waits for the class, so the second ends on the next success and has its own summary.
func TestARefusalThatLandsDuringARecoveryOfTheSameClassIsNotForgotten(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	tr := tn.tracker()
	refuse(t, tr, tenantA, 1, signoutage.GrantIssuance)
	w.clk.Advance(time.Minute)
	landed := false
	tr.Boundary = func(p outage.Point) error {
		if p == outage.PointAfterRecover && !landed {
			landed = true
			return tr.Refused(ctx(t), tenantA, signoutage.GrantIssuance) // the work of another goroutine, refused just after the first outage ended
		}
		return nil
	}
	if err := tr.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(time.Minute)
	if err := tr.Recovered(ctx(t), tenantA, signoutage.GrantIssuance); err != nil {
		t.Fatal(err)
	}
	if n, err := tr.Settle(ctx(t), tenantA); err != nil || n != 2 {
		t.Fatalf("Settle wrote %d (%v); want 2, one for each outage: the second refusal was forgotten by the process", n, err)
	}
}
