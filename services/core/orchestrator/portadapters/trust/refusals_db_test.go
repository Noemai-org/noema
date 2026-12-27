package trustport

// TRU-14, A2156 (Interim; REQ-TRU-001, REQ-TRU-002, REQ-TRU-003, REQ-AUD-001, REQ-SEC-004; INV-03, INV-12, EC-E16): a refusal at T1 with no admitted intent leaves exactly one TRUST_REFUSED on the Record, or
// a place in one summary beyond the limit the enterprise sets, and never a decision or a grant. Real PostgreSQL, the real hash chain, the tenant's own logins. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	refUser  = "usr_synth0001"
	refCorr  = "corr_synth0001"
	refTurn  = "0a1b2c3d-0000-4000-8000-0000000000a1"
	refTurn2 = "0a1b2c3d-0000-4000-8000-0000000000a2"
)

type refWorld struct {
	admin, trust, reader, console *pgxpool.Pool
	signers                       map[string]chain.Signer
	uncounted                     []error
}

func newRefWorld(t *testing.T) *refWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(recCtx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(recCtx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A')`, recTenant); err != nil {
		t.Fatal(err)
	}
	return &refWorld{admin: admin, trust: testpg.TenantLogin(t, admin, dsn, "trust_rw", recTenant), reader: testpg.TenantLogin(t, admin, dsn, "record_read", recTenant),
		console: testpg.EmitterLogin(t, admin, dsn, recTenant, "admin"), signers: recordsig.For(t, admin, "refusals", nil, "core-trust")}
}

// adapter is a new process: its own clock, ID source and memory over the same database.
func (w *refWorld) adapter(t *testing.T, seed int64) *RefusalAdapter {
	t.Helper()
	clk := clock.NewManual(recEpoch)
	idg := ids.New(clk, rand.New(rand.NewSource(seed)))
	a, err := NewRefusalAdapter(RefusalConfig{Begin: recPool{w.trust}, Appender: &chain.Appender{Clock: clk, IDs: idg, Signers: w.signers}, IDs: idg, TxTimeout: recTxTimeout,
		Uncounted: func(_ string, err error) { w.uncounted = append(w.uncounted, err) }})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func refRequest(raw, turn string) intake.RefusalRequest {
	return intake.NewRefusal(intake.Session{TenantID: recTenant, PrincipalID: refUser}, refCorr, raw, turn)
}

func (w *refWorld) limit(t *testing.T, n, seconds int) {
	t.Helper()
	if _, err := w.console.Exec(recCtx(t), `SELECT refusal_limit_set_t($1, $2, $3)`, n, seconds, recEpoch); err != nil {
		t.Fatal(err)
	}
}

// pass ends every open period: the windows and the settings move an hour into the past.
func (w *refWorld) pass(t *testing.T) {
	t.Helper()
	for _, q := range []string{`ALTER TABLE refusal_limit_setting DISABLE TRIGGER USER`, `UPDATE refusal_limit_setting SET set_at = set_at - interval '1 hour'`, `ALTER TABLE refusal_limit_setting ENABLE TRIGGER USER`,
		`UPDATE refusal_window SET window_start = window_start - interval '1 hour'`} {
		if _, err := w.admin.Exec(recCtx(t), q); err != nil {
			t.Fatal(err)
		}
	}
}

// refused is every event of the tenant's Record: each is a TRUST_REFUSED of 4.15 in one of its two forms, and there is no decision and no grant beside it.
func (w *refWorld) refused(t *testing.T) (single, summary []map[string]any) {
	t.Helper()
	rows, err := chain.ReadChain(recCtx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.EventType != "TRUST_REFUSED" || r.WrittenBy != "core-trust" || r.Actor != "core-trust" || r.Payload == nil {
			t.Fatalf("an event %s by %s", r.EventType, r.WrittenBy)
		}
		var version string
		if err := w.admin.QueryRow(recCtx(t), `SELECT schema_version FROM record_event WHERE seq = $1`, r.Seq).Scan(&version); err != nil || version != "4.15" {
			t.Errorf("schema version %s (%v)", version, err)
		}
		p := map[string]any{}
		if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil {
			t.Fatal(err)
		}
		p["correlation"] = r.CorrelationID
		if _, is := p["refused_count"]; is {
			var c contracts.RecordEventV6TrustRefusedSummaryPayload
			if err := c.UnmarshalJSON([]byte(*r.Payload)); err != nil {
				t.Errorf("a summary outside its contract: %v", err)
			}
			summary = append(summary, p)
			continue
		}
		var c contracts.RecordEventV6TrustRefusedNoIntentPayload
		if err := c.UnmarshalJSON([]byte(*r.Payload)); err != nil {
			t.Errorf("a refusal outside its contract: %v", err)
		}
		single = append(single, p)
	}
	var others int
	if err := w.admin.QueryRow(recCtx(t), `SELECT (SELECT count(*) FROM decision_record) + (SELECT count(*) FROM decision_grant)`).Scan(&others); err != nil || others != 0 {
		t.Errorf("%d decisions and grants (%v), want none", others, err)
	}
	return single, summary
}

func (w *refWorld) counts(t *testing.T) string {
	t.Helper()
	single, summary := w.refused(t)
	out := fmt.Sprint(len(single))
	for _, s := range summary {
		out += fmt.Sprintf("+%v", s["refused_count"])
	}
	return out
}

func hashOf(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestA2156ARefusalWithNoIntentIsOneEventWithTheHashOfTheRawReferenceAndNoDecision(t *testing.T) {
	w := newRefWorld(t)
	a := w.adapter(t, 1)
	refs := []string{"int_synthnone@1", "", "int_synth0001", "\x00\xff not text \n", strings.Repeat("9", 1<<20), `"},"decision":"ALLOW"`}
	for i, raw := range refs {
		if err := a.RecordRefusal(recCtx(t), refRequest(raw, fmt.Sprintf("0a1b2c3d-0000-4000-8000-0000000001%02d", i))); err != nil {
			t.Fatalf("reference %d: %v", i, err)
		}
	}
	single, summary := w.refused(t)
	if len(single) != len(refs) || len(summary) != 0 {
		t.Fatalf("%d refusals and %d summaries, want %d and none", len(single), len(summary), len(refs))
	}
	for i, p := range single {
		want := map[string]any{"principal_ref": refUser, "reason_codes": []any{"INTENT_INVALID"}, "reference_hash": hashOf(refs[i]), "correlation": refCorr}
		if !reflect.DeepEqual(p, want) {
			t.Errorf("reference %d: %v, want %v", i, p, want)
		}
	}
}

func TestA2156TheSameRequestAskedAgainIsOneRefusalInAnyProcessAndAnotherTurnIsAnother(t *testing.T) {
	w := newRefWorld(t)
	w.limit(t, 2, 60)
	first := refRequest("int_synthnone@1", refTurn)
	for seed := range int64(3) { // a new process each time
		if err := w.adapter(t, seed).RecordRefusal(recCtx(t), first); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.counts(t); got != "1" {
		t.Fatalf("three times one request: %s", got)
	}
	var wg sync.WaitGroup
	for range 8 {
		a := w.adapter(t, 9)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", refTurn2)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := w.counts(t); got != "2" {
		t.Errorf("a second turn, eight times at once: %s, want 2", got)
	}
	// The replays used no place of the limit, so they are in no summary.
	w.pass(t)
	if err := w.adapter(t, 10).SweepDue(recCtx(t), recTenant, 10); err != nil {
		t.Fatal(err)
	}
	if got := w.counts(t); got != "2" {
		t.Errorf("after the period: %s", got)
	}
}

func TestA2156ARequestWithNoKeyIsWrittenEachTime(t *testing.T) { // it cannot be told from another request, so none is dropped
	w := newRefWorld(t)
	a := w.adapter(t, 1)
	for _, turn := range []string{"", "", "TURN-1"} {
		if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", turn)); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.counts(t); got != "3" {
		t.Errorf("%s", got)
	}
}

func many(t *testing.T, a *RefusalAdapter, from, n int) {
	t.Helper()
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", fmt.Sprintf("0a1b2c3d-0000-4000-8000-%012d", from+i))); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}

func TestA2156BeyondTheLimitOneSummaryCountsTheRestExactlyAcrossARestart(t *testing.T) {
	w := newRefWorld(t)
	w.limit(t, 3, 60)
	many(t, w.adapter(t, 1), 0, 10)
	many(t, w.adapter(t, 2), 100, 7) // a restart in the middle of the period
	if got := w.counts(t); got != "3" {
		t.Fatalf("in the period: %s, want 3 refusals and no summary yet", got)
	}
	w.pass(t)
	many(t, w.adapter(t, 3), 200, 8) // several refusals find the ended period at once
	if got := w.counts(t); got != "6+14" {
		t.Fatalf("after the period: %s, want 3 more refusals and one summary of 14", got)
	}
	_, summary := w.refused(t)
	s := summary[0]
	from, err1 := time.Parse(time.RFC3339Nano, fmt.Sprint(s["counted_from"]))
	to, err2 := time.Parse(time.RFC3339Nano, fmt.Sprint(s["counted_to"]))
	if err1 != nil || err2 != nil || to.Sub(from) != time.Minute || s["principal_ref"] != refUser || s["correlation"] == refCorr {
		t.Errorf("the summary %v: want the principal, the one minute of the period and a correlation of its own", s)
	}
	w.pass(t)
	for range 2 { // nobody is refused again: the round closes the last period, once
		if err := w.adapter(t, 4).SweepDue(recCtx(t), recTenant, 10); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.counts(t); got != "6+14+5" { // 10 + 7 + 8 = 25 refusals: 6 events, 14 and 5
		t.Errorf("after the sweep: %s, want 6+14+5", got)
	}
}

func TestA2156ASweepClosesNoMoreThanItsPage(t *testing.T) {
	w := newRefWorld(t)
	w.limit(t, 1, 60)
	a := w.adapter(t, 1)
	for i := range 3 {
		for j := range 2 {
			r := refRequest("int_synthnone@1", fmt.Sprintf("0a1b2c3d-0000-4000-8000-0000000%02d%03d", i, j))
			r.PrincipalID = fmt.Sprintf("usr_synth000%d", i)
			if err := a.RecordRefusal(recCtx(t), r); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.pass(t)
	for _, want := range []string{"3+1+1", "3+1+1+1", "3+1+1+1"} {
		if err := a.SweepDue(recCtx(t), recTenant, 2); err != nil {
			t.Fatal(err)
		}
		if got := w.counts(t); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func TestA2156WhenTheCountCannotBeKeptTheRefusalItselfIsWritten(t *testing.T) {
	w := newRefWorld(t)
	w.limit(t, 1, 60)
	a := w.adapter(t, 1)
	if _, err := w.admin.Exec(recCtx(t), `REVOKE EXECUTE ON FUNCTION refusal_count_t(text, text, timestamp with time zone) FROM trust_rw`); err != nil {
		t.Fatal(err)
	}
	for _, turn := range []string{refTurn, refTurn2, refTurn2} {
		if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", turn)); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.counts(t); got != "2" || len(w.uncounted) != 3 {
		t.Errorf("%s with %d reports, want both refusals written although the limit is 1, and each report", got, len(w.uncounted))
	}
}

func TestA2156AnEventThatCannotBeWrittenIsAnErrorAndCountsNothing(t *testing.T) { // EC-E16
	w := newRefWorld(t)
	w.limit(t, 1, 60)
	a := w.adapter(t, 1)
	if _, err := w.admin.Exec(recCtx(t), `CREATE FUNCTION synth_no() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic'; END $$; CREATE TRIGGER synth_no BEFORE INSERT ON record_event FOR EACH ROW EXECUTE FUNCTION synth_no()`); err != nil {
		t.Fatal(err)
	}
	if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", refTurn)); err == nil {
		t.Fatal("no error, and the Record holds nothing")
	}
	var windows int
	if err := w.admin.QueryRow(recCtx(t), `SELECT count(*) FROM refusal_window`).Scan(&windows); err != nil || windows != 0 {
		t.Errorf("%d windows (%v): a refusal was counted and not written", windows, err)
	}
	if _, err := w.admin.Exec(recCtx(t), `DROP TRIGGER synth_no ON record_event`); err != nil {
		t.Fatal(err)
	}
	if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", refTurn)); err != nil || w.counts(t) != "1" {
		t.Errorf("asked again: %v, %s", err, w.counts(t))
	}
	many(t, a, 0, 2)
	w.pass(t)
	if _, err := w.admin.Exec(recCtx(t), `CREATE TRIGGER synth_no BEFORE INSERT ON record_event FOR EACH ROW EXECUTE FUNCTION synth_no()`); err != nil {
		t.Fatal(err)
	}
	if err := a.SweepDue(recCtx(t), recTenant, 5); err == nil {
		t.Error("a summary that was not written is no error")
	}
	if _, err := w.admin.Exec(recCtx(t), `DROP TRIGGER synth_no ON record_event`); err != nil {
		t.Fatal(err)
	}
	if err := a.SweepDue(recCtx(t), recTenant, 5); err != nil || w.counts(t) != "1+2" {
		t.Errorf("the next round: %v, %s; want the summary that failed", err, w.counts(t))
	}
}

func TestA2156ARefusalTheRecordCannotHoldIsAnErrorBeforeATransaction(t *testing.T) {
	b := &recBegin{tx: &recTx{}}
	clk := clock.NewManual(recEpoch)
	idg := ids.New(clk, rand.New(rand.NewSource(1)))
	a, err := NewRefusalAdapter(RefusalConfig{Begin: b, Appender: &chain.Appender{Clock: clk, IDs: idg}, IDs: idg, TxTimeout: time.Second, Uncounted: func(string, error) {}})
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*intake.RefusalRequest){
		"no correlation": func(r *intake.RefusalRequest) { r.CorrelationID = "" }, "another principal form": func(r *intake.RefusalRequest) { r.PrincipalID = "synthetic person" },
		"a raw reference for its hash": func(r *intake.RefusalRequest) { r.ReferenceHash = "int_synthnone@1" }, "no reason": func(r *intake.RefusalRequest) { r.ReasonCodes = nil },
	} {
		r := refRequest("int_synthnone@1", refTurn)
		change(&r)
		if err := a.RecordRefusal(recCtx(t), r); !errors.Is(err, ErrRecordRequest) || len(b.tenants) != 0 {
			t.Errorf("%s: %v with %d transactions", name, err, len(b.tenants))
		}
	}
	if err := a.RecordRefusal(context.Background(), refRequest("x", refTurn)); !errors.Is(err, ErrNoDeadline) {
		t.Errorf("no deadline: %v", err)
	}
	if _, err := NewRefusalAdapter(RefusalConfig{}); !errors.Is(err, ErrConfig) {
		t.Errorf("nothing configured: %v", err)
	}
}

// refIntents holds one intent of another tenant: this tenant is told that there is none.
type refIntents struct{ err error }

func (i refIntents) Get(context.Context, string, string, int) (intake.AdmittedIntent, error) {
	return intake.AdmittedIntent{}, i.err
}

type refEvaluator struct{ calls int }

func (e *refEvaluator) Evaluate(context.Context, intake.Request) (intake.Result, error) {
	e.calls++
	return intake.Result{}, errors.New("synthetic: not reached")
}

type refRecords struct{ Records }

// The Trust port refuses a reference that names no intent before the intake is asked: it is a refusal at T1 all the same, under the investigation that asked.
func TestA2156ThePortRecordsTheRefusalAndStillReturnsIt(t *testing.T) {
	w := newRefWorld(t)
	e := &refEvaluator{}
	p := Port{Evaluator: e, Intents: refIntents{intake.ErrNotFound}, Records: refRecords{}, Refusals: w.adapter(t, 1)}
	s := orchestrator.Session{TenantID: recTenant, PrincipalID: refUser}
	in := func(turn string) context.Context {
		return orchestrator.WithTurnID(telemetry.WithCorrelation(recCtx(t), refCorr), turn)
	}
	for ref, want := range map[string]error{"int_synthnone@1": intake.ErrNotFound, "int_synthnone": ErrIntentRef} {
		for range 2 {
			if d, err := p.Decide(in(refTurn), s, ref, orchestrator.EvidenceRef{}); !errors.Is(err, want) || errors.Is(err, ErrRefusalNotRecorded) || d.Outcome != "" {
				t.Errorf("%s: %v %v", ref, d, err)
			}
		}
	}
	p.Intents = refIntents{} // the stored intent names no correlation
	if _, err := p.Decide(in(refTurn2), s, "int_synthnone@1", orchestrator.EvidenceRef{}); !errors.Is(err, ErrIntentRef) {
		t.Error(err)
	}
	single, _ := w.refused(t)
	if len(single) != 3 || e.calls != 0 {
		t.Fatalf("%d refusals, %d evaluations; want 3 and none", len(single), e.calls)
	}
	for _, r := range single {
		if r["correlation"] != refCorr || r["principal_ref"] != refUser {
			t.Errorf("%v", r)
		}
	}
	// A store that cannot answer is not a refusal; a Record that cannot is said.
	p.Intents = refIntents{errors.New("synthetic: the store is down")}
	if _, err := p.Decide(in(refTurn), s, "int_synthnone@2", orchestrator.EvidenceRef{}); err == nil || errors.Is(err, ErrRefusalNotRecorded) {
		t.Error(err)
	}
	p.Intents = refIntents{intake.ErrNotFound}
	var said []string
	p.Stopped = func(outcome, _ string, reasons []string, cause error) {
		said = append(said, outcome, reasons[0], fmt.Sprint(errors.Is(cause, ErrRecordRequest)))
	}
	if _, err := p.Decide(recCtx(t), s, "int_synthnone@1", orchestrator.EvidenceRef{}); !errors.Is(err, intake.ErrNotFound) || !errors.Is(err, ErrRefusalNotRecorded) {
		t.Errorf("no investigation: %v; want the refusal and that it is not recorded", err)
	}
	if got := w.counts(t); got != "3" || !reflect.DeepEqual(said, []string{"REJECT", "INTENT_INVALID", "true"}) {
		t.Errorf("%s, reported %v", got, said)
	}
}

// A commit whose answer is lost is reported and nothing more is written: the refusal may be counted already, and a second event would count it twice.
func TestA2156ALostCommitIsAnErrorAndIsNotFollowedByASecondWrite(t *testing.T) {
	w := newRefWorld(t)
	a := w.adapter(t, 1)
	b := &lostCommit{pool: w.trust}
	a.begin = b
	if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", refTurn)); !errors.Is(err, ErrCommit) || b.begun != 1 {
		t.Errorf("%v after %d transactions", err, b.begun)
	}
	a.begin = recPool{w.trust}
	if err := a.RecordRefusal(recCtx(t), refRequest("int_synthnone@1", refTurn)); err != nil || w.counts(t) != "1" {
		t.Errorf("asked again: %v, %s", err, w.counts(t))
	}
}

type lostCommit struct {
	pool  *pgxpool.Pool
	begun int
}

func (l *lostCommit) Begin(ctx context.Context, _ string) (pgx.Tx, error) {
	l.begun++
	tx, err := l.pool.Begin(ctx)
	return lostTx{tx}, err
}

type lostTx struct{ pgx.Tx }

func (l lostTx) Commit(ctx context.Context) error {
	if err := l.Tx.Commit(ctx); err != nil {
		return err
	}
	return errors.New("synthetic: the answer was lost")
}
