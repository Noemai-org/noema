package pgread_test

// AMB-05 (REQ-AMB-006, US-11; INV-12, INV-30): the Postgres read behind the clarification timer. The investigation's state comes from its row (read as the tenant's orchestrator
// login: row-level security binds the tenant), and its times from the Record (read as the tenant's record_read login): the last activity is the latest INPUT_RECEIVED or
// CLARIFICATION_ANSWERED of its correlation, the options were issued at the latest CLARIFICATION_REQUESTED, and they are expired when a CLARIFICATION_EXPIRED follows it. Nothing
// here is guessed: a fact the Record does not hold is an error. These tests need the signing extension (the CI database has it). All data is SYNTHETIC.

import (
	"context"
	"errors"
	"math/rand"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse/pgread"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	tenantA, tenantB = "ten_aa", "ten_bb"
	invA             = "inv_AA11"
	corrA            = "corr_AA11"
)

var epoch = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

func cx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return c
}

type world struct {
	admin        *pgxpool.Pool
	orchA, orchB *pgxpool.Pool
	recA         *pgxpool.Pool
	app          *chain.Appender
	clk          *clock.Manual
	reader       pgread.Reader
}

// TestMain stops the shared server of testpg when the tests of this package end.
func TestMain(m *testing.M) { testpg.Main(m) }

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(cx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(cx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'T')`, id); err != nil {
			t.Fatal(err)
		}
	}
	clk := clock.NewManual(epoch)
	w := &world{admin: admin, clk: clk,
		orchA: testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", tenantA), orchB: testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", tenantB),
		recA: testpg.TenantLogin(t, admin, dsn, "record_read", tenantA)}
	w.app = &chain.Appender{Clock: clk, IDs: ids.New(clk, rand.New(rand.NewSource(1))), Signers: recordsig.For(t, admin, "lapse", nil, "core-workflows")}
	cfg, err := lapse.New(10*time.Minute, 30*time.Minute, 72*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	w.reader = pgread.Reader{Investigations: w.orchA, Rules: lapse.Always(cfg), Record: func(tenant string) chain.Queryer {
		if tenant == tenantA {
			return w.recA
		}
		return nil
	}}
	return w
}

// investigate makes an investigation row of the tenant in a state, through the administrator (the machine and the store are not what is under test).
func (w *world) investigate(t *testing.T, tenant, inv, corr, state string) {
	t.Helper()
	if _, err := w.admin.Exec(cx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		VALUES ($1, $2, $3, $4, 'RECEIVED', 0, 'usr_01', 'customer', 'ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`, tenant, inv, "recev_"+inv[4:], corr); err != nil {
		t.Fatal(err)
	}
	if state != "RECEIVED" {
		if _, err := w.admin.Exec(cx(t), `UPDATE investigation SET state = $3, state_version = 1 WHERE tenant_id = $1 AND investigation_id = $2`, tenant, inv, state); err != nil {
			t.Fatal(err)
		}
	}
}

// event appends a Record event of the correlation at the clock's time (as core-workflows through the tenant's orchestrator login).
func (w *world) event(t *testing.T, pool *pgxpool.Pool, tenant, corr, typ string, at time.Duration) {
	t.Helper()
	w.clk.Advance(epoch.Add(at).Sub(w.clk.Now())) // the Manual clock only moves forward: the events are appended in time order
	tx, err := pool.BeginTx(cx(t), pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.app.Append(cx(t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-workflows", Actor: "core-workflows", EventType: typ, ObjectRef: "obj_" + typ}); err != nil {
		_ = tx.Rollback(cx(t))
		t.Fatal(err)
	}
	if err := tx.Commit(cx(t)); err != nil {
		t.Fatal(err)
	}
}

func TestTheFactsOfAWaitingInvestigationComeFromItsRowAndItsRecord(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_REQUESTED", time.Minute)
	w.event(t, w.orchA, tenantA, "corr_OTHER", "INPUT_RECEIVED", 9*time.Minute) // another correlation's activity is nobody's but its own
	got, err := w.reader.Facts(cx(t), tenantA, invA)
	if err != nil {
		t.Fatal(err)
	}
	want := lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: epoch, OptionsIssued: epoch.Add(time.Minute)}
	if got != want {
		t.Fatalf("facts %+v; want %+v", got, want)
	}
}

func TestAnAnswerMovesTheLastActivityAndAnExpiryMarksTheOptionsExpired(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_REQUESTED", time.Minute)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_ANSWERED", 4*time.Minute)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_REQUESTED", 5*time.Minute)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_EXPIRED", 16*time.Minute)
	got, err := w.reader.Facts(cx(t), tenantA, invA)
	if err != nil {
		t.Fatal(err)
	}
	want := lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: epoch.Add(4 * time.Minute), OptionsIssued: epoch.Add(5 * time.Minute), OptionsExpired: true}
	if got != want {
		t.Fatalf("facts %+v; want %+v", got, want)
	}
}

func TestANewRequestAfterAnExpiryIsNotExpired(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_REQUESTED", time.Minute)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_EXPIRED", 12*time.Minute)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_REQUESTED", 13*time.Minute)
	got, err := w.reader.Facts(cx(t), tenantA, invA)
	if err != nil || got.OptionsExpired || !got.OptionsIssued.Equal(epoch.Add(13*time.Minute)) {
		t.Fatalf("facts %+v, %v; want the new options (13 minutes) and not expired", got, err)
	}
}

func TestADormantInvestigationHasItsLastActivityAndNoOptionsAreNeeded(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "DORMANT")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 2*time.Minute)
	got, err := w.reader.Facts(cx(t), tenantA, invA)
	if err != nil || got.State != "DORMANT" || !got.LastActivity.Equal(epoch.Add(2*time.Minute)) {
		t.Fatalf("facts %+v, %v; want DORMANT with the last activity at 2 minutes", got, err)
	}
}

func TestAnotherTenantsInvestigationIsNotFoundAndAMissingRecordIsAnError(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantB, "inv_BB22", "corr_BB22", "DORMANT")
	if _, err := w.reader.Facts(cx(t), tenantA, "inv_BB22"); err == nil {
		t.Error("tenant A read tenant B's investigation")
	}
	w.investigate(t, tenantA, invA, corrA, "DORMANT")
	noRecord := w.reader
	noRecord.Record = func(string) chain.Queryer { return nil }
	if _, err := noRecord.Facts(cx(t), tenantA, invA); err == nil {
		t.Error("facts were given with no Record reader: a missing fact is an error, never a guess")
	}
}

func TestTheNextLapseIsTheConfigsDueTimeOverTheFacts(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	w.event(t, w.orchA, tenantA, corrA, "CLARIFICATION_REQUESTED", time.Minute)
	due, err := w.reader.NextLapse(cx(t), tenantA, invA)
	if err != nil || due.Action != string(lapse.ExpireOptions) || !due.DueAt.Equal(epoch.Add(11*time.Minute)) {
		t.Fatalf("%+v, %v; want EXPIRE_OPTIONS at 11 minutes", due, err)
	}
}

func TestAnInvestigationThatIsNotWaitingHasNothingDue(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "EVALUATING")
	due, err := w.reader.NextLapse(cx(t), tenantA, invA)
	if err != nil || due.Action != "" || !due.DueAt.IsZero() {
		t.Fatalf("%+v, %v; want nothing due", due, err)
	}
}

func TestTheWaitingListHoldsTheTenantsAwaitingAndDormantInvestigationsOnly(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, "inv_AA11", "corr_AA11", "AWAITING_CLARIFICATION")
	w.investigate(t, tenantA, "inv_AA22", "corr_AA22", "DORMANT")
	w.investigate(t, tenantA, "inv_AA33", "corr_AA33", "EVALUATING")
	w.investigate(t, tenantB, "inv_BB11", "corr_BB11", "DORMANT")
	got, err := w.reader.Waiting(cx(t), tenantA)
	if err != nil || len(got) != 2 || got[0] != "inv_AA11" || got[1] != "inv_AA22" {
		t.Fatalf("waiting %v, %v; want inv_AA11 and inv_AA22 of tenant A only", got, err)
	}
	if _, err := (pgread.Reader{}).Waiting(cx(t), tenantA); err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("a reader with no pool gave %v; want a configuration error", err)
	}
}

// events with a payload, as the writers record them.
func (w *world) eventWith(t *testing.T, typ, object string, payload map[string]any, at time.Duration) {
	t.Helper()
	w.eventOf(t, corrA, typ, object, payload, at)
}

func (w *world) eventOf(t *testing.T, corr, typ, object string, payload map[string]any, at time.Duration) {
	t.Helper()
	w.clk.Advance(epoch.Add(at).Sub(w.clk.Now()))
	tx, err := w.orchA.BeginTx(cx(t), pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.app.Append(cx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "core-workflows", Actor: "core-workflows", EventType: typ, ObjectRef: object, Payload: payload}); err != nil {
		_ = tx.Rollback(cx(t))
		t.Fatal(err)
	}
	if err := tx.Commit(cx(t)); err != nil {
		t.Fatal(err)
	}
}

// A814: the options' ten minutes belong to a question that offers options. A question for a value offers none, so its next lapse is dormancy.
func TestAQuestionForAValueHasNoOptionsToExpire(t *testing.T) {
	for mode, want := range map[string]lapse.Action{"SLOT": lapse.GoDormant, "OPTIONS": lapse.ExpireOptions, "ATTRIBUTE": lapse.ExpireOptions} {
		w := newWorld(t)
		w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
		w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
		w.eventWith(t, "CLARIFICATION_REQUESTED", "clr_AA11", map[string]any{"clarification_id": "clr_AA11", "mode": mode}, time.Minute)
		due, err := w.reader.NextLapse(cx(t), tenantA, invA)
		if err != nil || due.Action != string(want) {
			t.Errorf("%s: %+v, %v; want %s", mode, due, err, want)
		}
	}
}

// REQ-AMB-006: a resume and an answer that came too late for its options are both the person's activity, so the thirty minutes start again; an answer closes the options. Another move of the
// investigation is nobody's activity.
func TestAResumeAndAnAnswerAreActivityAndAnAnswerClosesTheOptions(t *testing.T) {
	move := func(from, to string) map[string]any { return map[string]any{"from": from, "to": to} }
	for name, c := range map[string]struct {
		typ     string
		payload map[string]any
		want    lapse.Investigation
	}{
		"a resume":       {"INVESTIGATION_RESUMED", nil, lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: epoch.Add(5 * time.Minute), OptionsIssued: epoch.Add(time.Minute)}},
		"a late answer":  {"INVESTIGATION_STATE_CHANGED", move("AWAITING_CLARIFICATION", "INTERPRETING"), lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: epoch.Add(5 * time.Minute), OptionsIssued: epoch.Add(time.Minute)}},
		"another move":   {"INVESTIGATION_STATE_CHANGED", move("EVALUATING", "AWAITING_CLARIFICATION"), lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: epoch, OptionsIssued: epoch.Add(time.Minute)}},
		"a run again":    {"INVESTIGATION_STATE_CHANGED", move("EVALUATING", "INTERPRETING"), lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: epoch, OptionsIssued: epoch.Add(time.Minute)}},
		"a saved answer": {"CLARIFICATION_ANSWERED", nil, lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: epoch.Add(5 * time.Minute)}},
	} {
		w := newWorld(t)
		w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
		w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
		w.eventWith(t, "CLARIFICATION_REQUESTED", "clr_AA11", map[string]any{"mode": "OPTIONS"}, time.Minute)
		w.eventWith(t, c.typ, "obj_later", c.payload, 5*time.Minute)
		in, question, err := w.reader.FactsAt(cx(t), tenantA, "AWAITING_CLARIFICATION", corrA)
		if err != nil || in != c.want || question != "clr_AA11" {
			t.Errorf("%s: %+v question %q, %v; want %+v", name, in, question, err, c.want)
		}
	}
}

// A2160 (REQ-RES-005, REQ-AMB-006): the core's own repeat of an evaluation is recorded as a resume of the investigation itself. Nobody was there: it is not the person's activity, and the question that ends
// the wait still starts their thirty minutes.
func TestA2160ARepeatedEvaluationIsNotThePersonsActivity(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	w.eventWith(t, "INVESTIGATION_STATE_CHANGED", invA, map[string]any{"from": "WAITING", "to": "EVALUATING"}, time.Hour)
	w.eventWith(t, "INVESTIGATION_RESUMED", invA, map[string]any{"investigation_id": invA, "state_version": 4, "repeat": 1}, 2*time.Hour)
	in, _, err := w.reader.FactsAt(cx(t), tenantA, "AWAITING_CLARIFICATION", corrA)
	if err != nil || !in.LastActivity.Equal(epoch) {
		t.Errorf("after the repeat: %+v, %v; want the person's own message", in, err)
	}
	w.eventWith(t, "CLARIFICATION_REQUESTED", "clr_AA11", map[string]any{"mode": "OPTIONS"}, 3*time.Hour)
	in, _, err = w.reader.FactsAt(cx(t), tenantA, "AWAITING_CLARIFICATION", corrA)
	if err != nil || !in.LastActivity.Equal(epoch.Add(3*time.Hour)) {
		t.Errorf("after the question: %+v, %v; want the time it was asked", in, err)
	}
}

func TestTheWaitingRowsCarryTheirVersions(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "DORMANT")
	got, err := w.reader.WaitingAt(cx(t), tenantA)
	if err != nil || len(got) != 1 || got[0] != (pgread.WaitingRow{InvestigationID: invA, Version: 1}) {
		t.Fatalf("waiting %+v, %v", got, err)
	}
}

// A1972: the node of the latest admitted intent of the conversation selects the pack whose times apply; no other conversation's does.
func TestTheTimesAreAskedForTheNodeOfTheLatestAdmittedIntent(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	asked := ""
	w.reader.Rules = func(_ context.Context, tenant, node string) (lapse.Config, error) {
		asked = tenant + "|" + node
		return lapse.New(10*time.Minute, 20*time.Minute, time.Hour)
	}
	next := func(want string) {
		t.Helper()
		if got, err := w.reader.NextLapse(cx(t), tenantA, invA); err != nil || asked != tenantA+"|"+want || !got.DueAt.Equal(epoch.Add(20*time.Minute)) {
			t.Errorf("asked %q, due %+v, %v; want the times of node %q", asked, got, err, want)
		}
	}
	next("")
	w.eventWith(t, "INTENT_ADMITTED", "int_synth01", map[string]any{"intent_node": "node.a", "version": 1}, 0)
	next("node.a")
	w.eventWith(t, "INTENT_ADMITTED", "int_synth01", map[string]any{"intent_node": "node.b", "version": 2}, 0)
	w.eventOf(t, "corr_OTHER", "INTENT_ADMITTED", "int_synth02", map[string]any{"intent_node": "node.c", "version": 1}, 0)
	next("node.b")
	w.reader.Rules = func(context.Context, string, string) (lapse.Config, error) {
		return lapse.Config{}, errors.New("synthetic")
	}
	if got, err := w.reader.NextLapse(cx(t), tenantA, invA); err == nil || got.Action != "" {
		t.Errorf("no times: %+v, %v; want an error, never nothing due", got, err)
	}
}

// A1972, INV-16: an admission that names no intent node is an error, never the times of an intent no pack declares.
func TestAnAdmissionThatNamesNoNodeIsAnError(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	w.eventWith(t, "INTENT_ADMITTED", "int_synth01", map[string]any{"version": 1}, 0)
	if in, err := w.reader.Facts(cx(t), tenantA, invA); err == nil || in != (lapse.Investigation{}) {
		t.Errorf("facts %+v, %v; want an error and no facts", in, err)
	}
}
