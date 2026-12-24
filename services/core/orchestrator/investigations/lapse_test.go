package investigations_test

// AMB-05 (REQ-AMB-006, US-11; INV-12, INV-16, INV-30, EC-E16): applying a lapse and recording a resume, over real PostgreSQL. Each is one transaction with its Record event, decided from the row and
// the Record at the core's own clock and never from the timer that asked. All data is SYNTHETIC; the three times are given here, never read from the code.

import (
	"context"
	"errors"
	"math/rand"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse/pgread"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const lpInv, lpCorr, lpQuestion = "inv_AA11", "corr_AA11", "clr_AA11"

type lapseWorld struct {
	*storeWorld
	clk   *clock.Manual
	recA  *pgxpool.Pool
	facts pgread.Reader
	l     investigations.Lapses
}

func newLapseWorld(t *testing.T) *lapseWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'T')`, id); err != nil {
			t.Fatal(err)
		}
	}
	clk := clock.NewManual(testEpoch)
	w := &lapseWorld{storeWorld: &storeWorld{admin: admin, inputs: &fakeInputs{}, orchA: testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", tenantA)}, clk: clk, recA: testpg.TenantLogin(t, admin, dsn, "record_read", tenantA)}
	w.storeA = &investigations.Store{Pool: w.orchA, Inputs: w.inputs, Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, rand.New(rand.NewSource(1))), Signers: recordsig.For(t, admin, "lapse", nil, "core-workflows")}}
	rule, err := lapse.New(10*time.Minute, 30*time.Minute, 72*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	table, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	w.facts = pgread.Reader{Investigations: w.orchA, Rules: lapse.Always(rule), Record: func(string) chain.Queryer { return w.recA }}
	w.l = investigations.Lapses{Store: w.storeA, Machine: &orchestrator.Machine{Table: table}, Facts: w.facts, Rules: lapse.Always(rule), Clock: clk}
	if _, err := admin.Exec(ctx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		VALUES ($1, $2, 'recev_AA11', $3, 'RECEIVED', 0, $4, $5, $6)`, tenantA, lpInv, lpCorr, sessA.PrincipalID, string(session.RoleEndUser), authnA); err != nil {
		t.Fatal(err)
	}
	w.append(t, "INPUT_RECEIVED", "obj_input", nil)
	w.append(t, "CLARIFICATION_REQUESTED", lpQuestion, map[string]any{"clarification_id": lpQuestion, "mode": "OPTIONS"})
	w.set(t, "AWAITING_CLARIFICATION")
	return w
}

func (w *lapseWorld) set(t *testing.T, state string) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `UPDATE investigation SET state = $1, state_version = state_version + 1 WHERE investigation_id = $2`, state, lpInv); err != nil {
		t.Fatal(err)
	}
}

func (w *lapseWorld) append(t *testing.T, typ, object string, payload map[string]any) {
	t.Helper()
	tx, err := w.orchA.BeginTx(ctx(t), pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := w.storeA.Appender.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: lpCorr, WrittenBy: "core-workflows", Actor: "core-workflows", EventType: typ, ObjectRef: object, Payload: payload}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}

func (w *lapseWorld) apply(t *testing.T, a lapse.Action) bool {
	t.Helper()
	ok, err := w.l.Apply(ctx(t), tenantA, lpInv, a)
	if err != nil {
		t.Fatalf("%s: %v", a, err)
	}
	return ok
}

// REQ-AMB-006: each lapse at its own instant and not a second before, in order, each with its one event; applied again, or asked for out of turn, it changes nothing.
func TestEachLapseIsAppliedOnceAtItsTimeWithItsEvent(t *testing.T) {
	w := newLapseWorld(t)
	base := len(w.events(t, tenantA))
	at := testEpoch
	for _, c := range []struct {
		action  lapse.Action
		after   time.Duration
		state   string
		version int64
		event   string
	}{
		{lapse.ExpireOptions, 10 * time.Minute, "AWAITING_CLARIFICATION", 1, `CLARIFICATION_EXPIRED|core-workflows|corr_AA11|{"clarification_id": "clr_AA11"}`},
		{lapse.GoDormant, 30 * time.Minute, "DORMANT", 2, `INVESTIGATION_STATE_CHANGED|core-workflows|corr_AA11|`},
		{lapse.ExpireDormant, 72 * time.Hour, "EXPIRED", 3, `INVESTIGATION_STATE_CHANGED|core-workflows|corr_AA11|`},
	} {
		w.clk.Advance(at.Add(c.after - time.Second).Sub(w.clk.Now()))
		if w.apply(t, c.action) {
			t.Fatalf("%s was applied a second early", c.action)
		}
		w.clk.Advance(time.Second)
		for _, other := range []lapse.Action{lapse.ExpireOptions, lapse.GoDormant, lapse.ExpireDormant} {
			if other != c.action && w.apply(t, other) {
				t.Fatalf("%s was applied when %s was due", other, c.action)
			}
		}
		if !w.apply(t, c.action) || w.apply(t, c.action) {
			t.Fatalf("%s: want it applied once and not twice", c.action)
		}
		base++
		ev := w.events(t, tenantA)
		if state, version := w.row(t, tenantA, lpInv); state != c.state || version != c.version || len(ev) != base || !strings.HasPrefix(ev[base-1], c.event) {
			t.Fatalf("%s: row %s@%d, %d events, last %s", c.action, state, version, len(ev), ev[len(ev)-1])
		}
	}
}

// EC-E16: the Record refuses the event, or the commit does not happen: neither the event nor the move stands, and the next attempt applies it.
func TestALapseWhoseEventIsRefusedMovesNothing(t *testing.T) {
	w := newLapseWorld(t)
	w.clk.Advance(30 * time.Minute)
	if !w.apply(t, lapse.ExpireOptions) {
		t.Fatal("the options did not expire")
	}
	n := len(w.events(t, tenantA))
	good := w.storeA.Appender
	w.storeA.Appender = &chain.Appender{Clock: w.clk, IDs: good.IDs, Signers: map[string]chain.Signer{}}
	if ok, err := w.l.Apply(ctx(t), tenantA, lpInv, lapse.GoDormant); ok || err == nil {
		t.Fatalf("applied %v, %v; want the refusal", ok, err)
	}
	if state, version := w.row(t, tenantA, lpInv); state != "AWAITING_CLARIFICATION" || version != 1 || len(w.events(t, tenantA)) != n {
		t.Fatalf("row %s@%d, %d events; want nothing changed", state, version, len(w.events(t, tenantA)))
	}
	w.storeA.Appender = good
	if !w.apply(t, lapse.GoDormant) {
		t.Error("the next attempt did not apply it")
	}
}

// INV-30: the person answered while the timer slept. Whatever the timer asks for, the facts decide: the answer moved the last activity, so nothing is due.
func TestAnAnswerBeforeTheLapseKeepsTheInvestigationWaiting(t *testing.T) {
	w := newLapseWorld(t)
	w.clk.Advance(9 * time.Minute)
	w.append(t, "CLARIFICATION_ANSWERED", lpQuestion, map[string]any{"clarification_id": lpQuestion})
	w.clk.Advance(29 * time.Minute)
	for _, a := range []lapse.Action{lapse.ExpireOptions, lapse.GoDormant} {
		if w.apply(t, a) {
			t.Errorf("%s was applied after the answer", a)
		}
	}
}

// An answer that is being recorded at the instant of the lapse is either seen or waits: the lapse holds the Record from the read of its facts to its commit, so it never goes dormant over an answer.
func TestTheRecordCannotChangeBetweenTheFactsAndTheLapse(t *testing.T) {
	w := newLapseWorld(t)
	w.clk.Advance(30 * time.Minute)
	w.apply(t, lapse.ExpireOptions)
	appended := make(chan error, 1)
	w.l.Facts = factsHook{w.facts, func() {
		go func() {
			c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			tx, err := w.orchA.BeginTx(c, pgx.TxOptions{})
			if err == nil {
				if _, err = w.storeA.Appender.Append(c, tx, chain.Event{TenantID: tenantA, CorrelationID: lpCorr, WrittenBy: "core-workflows", Actor: "core-workflows", EventType: "CLARIFICATION_ANSWERED", ObjectRef: lpQuestion, Payload: map[string]any{"clarification_id": lpQuestion}}); err == nil {
					err = tx.Commit(c)
				}
			}
			appended <- err
		}()
		select {
		case err := <-appended:
			t.Error("an answer was recorded between the facts and the lapse")
			appended <- err
		case <-time.After(300 * time.Millisecond):
		}
	}}
	if !w.apply(t, lapse.GoDormant) {
		t.Fatal("the lapse was not applied")
	}
	if err := <-appended; err != nil {
		t.Fatal(err)
	}
	ev := w.events(t, tenantA)
	if !strings.HasPrefix(ev[len(ev)-2], "INVESTIGATION_STATE_CHANGED") || !strings.HasPrefix(ev[len(ev)-1], "CLARIFICATION_ANSWERED") {
		t.Errorf("events end %v; want the lapse and then the answer", ev[len(ev)-2:])
	}
}

// The answer moved the investigation while the lapse waited for the row: the lapse reads the row after that move, so nothing expires for an investigation that no longer waits.
func TestALapseReadsTheRowAfterAMoveThatHoldsIt(t *testing.T) {
	w := newLapseWorld(t)
	w.clk.Advance(10 * time.Minute)
	n := len(w.events(t, tenantA))
	tx, err := w.orchA.BeginTx(ctx(t), pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `UPDATE investigation SET state = 'INTERPRETING', state_version = 2 WHERE investigation_id = $1`, lpInv); err != nil {
		t.Fatal(err)
	}
	type result struct {
		ok  bool
		err error
	}
	got := make(chan result, 1)
	c := ctx(t)
	go func() {
		ok, err := w.l.Apply(c, tenantA, lpInv, lapse.ExpireOptions)
		got <- result{ok, err}
	}()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if r := <-got; r.ok || r.err != nil || len(w.events(t, tenantA)) != n {
		t.Errorf("applied %v, %v, %d new events; want nothing", r.ok, r.err, len(w.events(t, tenantA))-n)
	}
}

type factsHook struct {
	pgread.Reader
	after func()
}

func (f factsHook) FactsAt(c context.Context, tenant string, state orchestrator.State, corr string) (lapse.Investigation, string, error) {
	in, q, err := f.Reader.FactsAt(c, tenant, state, corr)
	f.after()
	return in, q, err
}

// REQ-SEC-004, INV-16: another tenant's investigation does not exist; facts that cannot be read or judged, a missing part and a context with no deadline are errors, and none of them writes.
func TestALapseThatCannotBeJudgedIsAnErrorAndWritesNothing(t *testing.T) {
	w := newLapseWorld(t)
	w.clk.Advance(30 * time.Minute)
	n := len(w.events(t, tenantA))
	noRecord, noRule, noClock := w.l, w.l, w.l
	noRecord.Facts = pgread.Reader{Investigations: w.orchA, Rules: w.l.Rules, Record: func(string) chain.Queryer { return nil }}
	noRule.Rules, noClock.Clock = nil, nil
	early := w.l
	early.Clock = clock.NewManual(testEpoch.Add(-time.Hour))
	for name, c := range map[string]struct {
		l           investigations.Lapses
		tenant, inv string
		action      lapse.Action
		want        error
	}{
		"another tenant": {w.l, tenantB, lpInv, lapse.ExpireOptions, investigations.ErrNoInvestigation}, "no such": {w.l, tenantA, "inv_ZZ99", lapse.ExpireOptions, investigations.ErrNoInvestigation},
		"no Record": {noRecord, tenantA, lpInv, lapse.ExpireOptions, pgread.ErrNoRecord}, "a clock before the facts": {early, tenantA, lpInv, lapse.ExpireOptions, lapse.ErrFacts},
		"no times": {noRule, tenantA, lpInv, lapse.ExpireOptions, investigations.ErrRequest}, "no clock": {noClock, tenantA, lpInv, lapse.ExpireOptions, investigations.ErrRequest},
		"no action": {w.l, tenantA, lpInv, lapse.None, investigations.ErrRequest},
	} {
		if ok, err := c.l.Apply(ctx(t), c.tenant, c.inv, c.action); ok || !errors.Is(err, c.want) {
			t.Errorf("%s: %v, %v; want %v", name, ok, err, c.want)
		}
	}
	if ok, err := w.l.Apply(context.Background(), tenantA, lpInv, lapse.ExpireOptions); ok || err == nil {
		t.Errorf("no deadline: %v, %v", ok, err)
	}
	if len(w.events(t, tenantA)) != n {
		t.Error("a refused lapse wrote an event")
	}
}

// REQ-AMB-006, US-11, EC-T06, INV-12: the resume is one event of the person who came back, then the move, in one transaction, made once however many ask.
func TestAResumeIsRecordedOnceAsThePersonWhoCameBack(t *testing.T) {
	w := newLapseWorld(t)
	w.set(t, "DORMANT")
	n := len(w.events(t, tenantA))
	inv := orchestrator.Investigation{ID: lpInv, State: "DORMANT", Version: 2}
	other := sessA
	other.PrincipalID = "usr_02"
	if _, err := w.storeA.Resume(ctx(t), other, w.l.Machine, inv, chain.StoredKind("end_user")+":usr_02", "int_AA11", 1); !errors.Is(err, investigations.ErrNoInvestigation) {
		t.Errorf("another person: %v; want no such investigation", err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var got orchestrator.Investigation
			if got, errs[i] = w.storeA.Resume(ctx(t), sessA, w.l.Machine, inv, chain.StoredKind("end_user")+":usr_01", "int_AA11", 1); errs[i] == nil && (got.State != "INTERPRETING" || got.Version != 3) {
				t.Errorf("resumed to %+v", got)
			}
		}()
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
		} else if !errors.Is(err, orchestrator.ErrStaleVersion) {
			t.Errorf("a second resume: %v; want ErrStaleVersion", err)
		}
	}
	ev := w.events(t, tenantA)[n:]
	if won != 1 || len(ev) != 2 || ev[0] != `INVESTIGATION_RESUMED|core-workflows|corr_AA11|{"prior_version": 1, "prior_intent_id": "int_AA11"}` || !strings.HasPrefix(ev[1], "INVESTIGATION_STATE_CHANGED|") {
		t.Fatalf("%d resumes, events %v; want one", won, ev)
	}
	var actor string
	if err := w.admin.QueryRow(ctx(t), `SELECT actor FROM record_event WHERE event_type = 'INVESTIGATION_RESUMED'`).Scan(&actor); err != nil || actor != chain.StoredKind("end_user")+":usr_01" {
		t.Errorf("actor %q, %v", actor, err)
	}
}

func TestOnlyADormantInvestigationIsResumed(t *testing.T) {
	w := newLapseWorld(t)
	n := len(w.events(t, tenantA))
	for _, state := range []string{"AWAITING_CLARIFICATION", "EXPIRED"} {
		if state != "AWAITING_CLARIFICATION" {
			w.set(t, "DORMANT")
			w.set(t, state)
		}
		_, v := w.row(t, tenantA, lpInv)
		if _, err := w.storeA.Resume(ctx(t), sessA, w.l.Machine, orchestrator.Investigation{ID: lpInv, State: "DORMANT", Version: v}, chain.StoredKind("end_user")+":usr_01", "int_AA11", 1); !errors.Is(err, orchestrator.ErrStaleVersion) {
			t.Errorf("%s: %v; want ErrStaleVersion", state, err)
		}
	}
	if len(w.events(t, tenantA)) != n {
		t.Error("a refused resume wrote an event")
	}
}

// INV-16: facts that say the options ran out and name no question are refused for that reason: an expiry always names its question.
func TestAnExpiryWithNoQuestionIsRefused(t *testing.T) {
	w := newLapseWorld(t)
	w.clk.Advance(10 * time.Minute)
	n := len(w.events(t, tenantA))
	w.l.Facts = noQuestion{w.facts}
	if ok, err := w.l.Apply(ctx(t), tenantA, lpInv, lapse.ExpireOptions); ok || err == nil || !strings.Contains(err.Error(), "names no question") {
		t.Errorf("applied %v, %v; want the refusal that names what is missing", ok, err)
	}
	if len(w.events(t, tenantA)) != n {
		t.Error("the refused expiry wrote an event")
	}
}

type noQuestion struct{ pgread.Reader }

func (f noQuestion) FactsAt(c context.Context, tenant string, state orchestrator.State, corr string) (lapse.Investigation, string, error) {
	in, _, err := f.Reader.FactsAt(c, tenant, state, corr)
	return in, "", err
}

// A caller that read the row before it went dormant again holds an older version: its resume is refused, whatever the state says now.
func TestAResumeOfAnOlderVersionIsRefused(t *testing.T) {
	w := newLapseWorld(t)
	w.set(t, "DORMANT")
	n := len(w.events(t, tenantA))
	old := orchestrator.Investigation{ID: lpInv, State: "DORMANT", Version: 1}
	if _, err := w.storeA.Resume(ctx(t), sessA, w.l.Machine, old, chain.StoredKind("end_user")+":usr_01", "int_AA11", 1); !errors.Is(err, orchestrator.ErrStaleVersion) {
		t.Errorf("%v; want ErrStaleVersion", err)
	}
	if state, version := w.row(t, tenantA, lpInv); state != "DORMANT" || version != 2 || len(w.events(t, tenantA)) != n {
		t.Errorf("row %s@%d; want nothing changed", state, version)
	}
}
