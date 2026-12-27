package main

// RCV-06, gap 4 (A1434, A1438) as amended by A1869, A1879, A1882 and A1891 (EXE-18; REQ-TRU-010, REQ-STM-001, REQ-STM-002; INV-04, INV-12, INV-30, AGENT-21; SYNTHETIC): an investigation moves
// from ESCALATING to ESCALATED only once Outcome has verified that its handoff arrived, through the orchestrator's own store on a real, migrated PostgreSQL, as the tenant's orchestrator login. The
// Record gains one INVESTIGATION_STATE_CHANGED with its existing payload and no member about the case. A second end writes nothing; an investigation that is not the case's, or not ESCALATING, is not
// moved. The end of a case is no proof: without a verified handoff the investigation stays ESCALATING, and the database refuses every other way to ESCALATED.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/outcome/handoff"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const endTenant = "ten_aa"

type endWorld struct {
	admin              *pgxpool.Pool
	dsn                string
	ends               escalationEnds
	rec                *chain.Appender
	orch, adm, tr, out *pgxpool.Pool
	arrivals           handoffArrivals
	version            int64         // of the tenant's default handoff setting
	trust              *pgxpool.Pool // Trust's own login, made by the first escalatedAbout
	turns              int           // each escalatedAbout is a turn of its own
}

func newEndWorld(t *testing.T) *endWorld { return newEndWorldWith(t, nil) }

// newEndWorldWith is the world whose Outcome signs with the given ring, or with a SYNTHETIC key of its own when nil.
func newEndWorldWith(t *testing.T, outcome *signing.Ring) *endWorld {
	t.Helper()
	ctx := endCtx(t)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A')`, endTenant); err != nil {
		t.Fatal(err)
	}
	base := map[string]chain.Signer{}
	if outcome != nil {
		for id, pub := range outcome.PublicKeys() {
			if _, err := admin.Exec(ctx, `SELECT key_register($1, 1, $2)`, outcomeIdentity, []byte(pub)); err != nil {
				t.Fatalf("register %s: %v", id, err)
			}
		}
		base[outcomeIdentity] = outcome
	}
	clk := clock.System{}
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, admin, "escalation_end", base, "core-workflows", "core-trust", "core-outcome", "admin")}
	pool := testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", endTenant)
	rec := &orchestratorRecorder{stores: map[string]*investigations.Store{endTenant: {Pool: pool, Appender: app, Inputs: noInputs{}}}, pools: map[string]*pgxpool.Pool{endTenant: pool}}
	ends, err := newEscalationEnds(rec)
	if err != nil {
		t.Fatal(err)
	}
	w := &endWorld{admin: admin, dsn: dsn, ends: ends, rec: app, orch: pool, adm: testpg.EmitterLogin(t, admin, dsn, endTenant, "admin"), tr: testpg.EmitterLogin(t, admin, dsn, endTenant, "core-trust"),
		out: testpg.TenantLogin(t, admin, dsn, "outcome_rw", endTenant)}
	w.arrivals = handoffArrivals{Verifiers: map[string]*handoff.Verifier{endTenant: {Pool: w.out, Rec: app, RollbackTimeout: 5 * time.Second}}, Ends: ends}
	return w
}

// inTx commits what f writes on the login.
func inTx(t *testing.T, p *pgxpool.Pool, f func(pgx.Tx) error) {
	t.Helper()
	tx, err := p.Begin(endCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(endCtx(t)) //nolint:errcheck // a commit makes it a no-op
	if err := f(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(endCtx(t)); err != nil {
		t.Fatal(err)
	}
}

// appendHandoffDecision is Trust's ESCALATE disposition of a correlation, made in ASSISTED unless extra says otherwise, bound to one version of the tenant's default setting (0 for none), and returns the handoff's reference.
func appendHandoffDecision(t *testing.T, p *pgxpool.Pool, rec *chain.Appender, tenant, corr, suffix string, version int64, extra map[string]any) string {
	t.Helper()
	payload := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE", "mode": "ASSISTED"}
	if version > 0 {
		payload["handoff_setting"] = map[string]any{"capability_id": "", "config_version": version}
	}
	for k, v := range extra {
		payload[k] = v
	}
	inTx(t, p, func(tx pgx.Tx) error {
		_, err := rec.Append(endCtx(t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-trust", Actor: "core-trust", EventType: "DECISION_MADE", ObjectRef: "dec_" + suffix,
			SchemaVersion: "3.0", Payload: payload})
		return err
	})
	return "hof_" + suffix
}

// setHandoff makes the next version of the tenant's default handoff setting and returns it.
func setHandoff(t *testing.T, p *pgxpool.Pool, rec *chain.Appender, tenant, corr string, current int64, destination string) int64 {
	t.Helper()
	r, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":"","expected_version":%d,"label":"SYNTHETIC desk",%s}`, current, destination)))
	if err != nil {
		t.Fatal(err)
	}
	inTx(t, p, func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: rec}).Set(endCtx(t), tx, tenant, endOperator, corr, r)
		return err
	})
	return current + 1
}

const (
	endOperator    = "operator:op_synthetic_1"
	toConsole      = `"destination":"CONSOLE_ONLY"`
	endCorrelation = "corr_esc0001"
)

func (w *endWorld) decide(t *testing.T, corr, suffix, destination string, extra map[string]any) string {
	t.Helper()
	w.version = setHandoff(t, w.adm, w.rec, endTenant, corr, w.version, destination)
	return appendHandoffDecision(t, w.tr, w.rec, endTenant, corr, suffix, w.version, extra)
}

func (w *endWorld) open(t *testing.T, ref string) {
	t.Helper()
	inTx(t, w.adm, func(tx pgx.Tx) error {
		_, _, err := (&openstore.Store{Appender: w.rec}).Open(endCtx(t), tx, endTenant, endOperator, ref)
		return err
	})
}

// verify runs Outcome's verifier alone, with no move.
func (w *endWorld) verify(t *testing.T, want int) {
	t.Helper()
	if rep, err := w.arrivals.Verifiers[endTenant].SweepDue(endCtx(t), endTenant, 10); err != nil || rep.Opened != want {
		t.Fatalf("verifier: %+v, %v; want %d opened", rep, err, want)
	}
}

func (w *endWorld) sweep(t *testing.T, limit int) {
	t.Helper()
	if err := w.arrivals.SweepDue(endCtx(t), endTenant, limit); err != nil {
		t.Fatalf("sweep: %v", err)
	}
}

func (w *endWorld) mustBe(t *testing.T, inv, state string, moves int) {
	t.Helper()
	if s, _ := w.state(t, inv); s != state || len(w.changes(t, inv)) != moves {
		t.Fatalf("%s is %s with %d changes; want %s and %d", inv, s, len(w.changes(t, inv)), state, moves)
	}
}

// seed plants an investigation of the case's correlation in the given state, as the run's own moves leave it (SYNTHETIC).
func (w *endWorld) seed(t *testing.T, inv, corr, state string) {
	ref := "recev_ESC" + inv[len(inv)-4:]
	t.Helper()
	if _, err := w.admin.Exec(endCtx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		VALUES ($1, $2, $4, $3, 'RECEIVED', 0, 'usr_01', $5, 'ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`, endTenant, inv, corr, ref, string(session.RoleEndUser)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(endCtx(t), `UPDATE investigation SET state = $1, state_version = 1 WHERE tenant_id = $2 AND investigation_id = $3`, state, endTenant, inv); err != nil {
		t.Fatal(err)
	}
}

func (w *endWorld) state(t *testing.T, inv string) (string, int64) {
	t.Helper()
	var s string
	var v int64
	if err := w.admin.QueryRow(endCtx(t), `SELECT state, state_version FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, endTenant, inv).Scan(&s, &v); err != nil {
		t.Fatal(err)
	}
	return s, v
}

func (w *endWorld) changes(t *testing.T, inv string) []map[string]any {
	t.Helper()
	rows, err := w.admin.Query(endCtx(t), `SELECT payload::text FROM record_event WHERE tenant_id = $1 AND event_type = 'INVESTIGATION_STATE_CHANGED' AND object_ref = $2 ORDER BY seq`, endTenant, inv)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var raw string
		var m map[string]any
		if err := rows.Scan(&raw); err != nil || json.Unmarshal([]byte(raw), &m) != nil {
			t.Fatalf("payload %q: %v", raw, err)
		}
		out = append(out, m)
	}
	return out
}

// noInputs stands for the store's input check, which only Start uses; the end never starts an investigation.
type noInputs struct{}

func (noInputs) Confirm(context.Context, orchestrator.Session, string, string) error {
	return errors.New("synthetic: the end never starts an investigation")
}

func endCtx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestA1869TheEndMovesAVerifiedHandoffToEscalatedOnceWithTheExistingPayload(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
	w.open(t, w.decide(t, endCorrelation, "arr0001", toConsole, nil))
	w.verify(t, 1)
	req := workflows.EndRequest{TenantID: endTenant, CorrelationID: endCorrelation, InvestigationID: "inv_esc0001"}
	if moved, err := w.ends.EndEscalation(endCtx(t), req); err != nil || !moved {
		t.Fatalf("moved %v, %v; want moved", moved, err)
	}
	if s, v := w.state(t, "inv_esc0001"); s != "ESCALATED" || v != 2 {
		t.Fatalf("state %s at %d; want ESCALATED at 2", s, v)
	}
	want := []map[string]any{{"investigation_id": "inv_esc0001", "from": "ESCALATING", "to": "ESCALATED", "from_version": float64(1), "to_version": float64(2)}}
	if got := w.changes(t, "inv_esc0001"); !reflect.DeepEqual(got, want) {
		t.Fatalf("INVESTIGATION_STATE_CHANGED %v; want exactly %v (no member about the case, A1438)", got, want)
	}
	// A second end (a replayed activity) finds the investigation ended and writes nothing.
	if moved, err := w.ends.EndEscalation(endCtx(t), req); err != nil || moved {
		t.Fatalf("second end: moved %v, %v; want nothing moved", moved, err)
	}
	w.sweep(t, 10)
	w.mustBe(t, "inv_esc0001", "ESCALATED", 1)
}

// Each case leaves the investigation ESCALATING: the end says so without an error, and the database refuses the same move made by hand on the orchestrator's own login.
func TestA1869WithoutAVerifiedHandoffTheInvestigationStaysEscalating(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, *endWorld){
		"no decision at all": func(*testing.T, *endWorld) {},
		"a decision with no setting": func(t *testing.T, w *endWorld) {
			w.open(t, appendHandoffDecision(t, w.tr, w.rec, endTenant, endCorrelation, "arr0001", 0, nil))
		},
		"a console item nobody opened":       func(t *testing.T, w *endWorld) { w.decide(t, endCorrelation, "arr0001", toConsole, nil) },
		"another correlation's was verified": func(t *testing.T, w *endWorld) { w.open(t, w.decide(t, "corr_other001", "arr0001", toConsole, nil)) },
		"an earlier handoff was verified, the latest was not": func(t *testing.T, w *endWorld) {
			w.open(t, w.decide(t, endCorrelation, "arr0001", toConsole, nil))
			w.decide(t, endCorrelation, "arr0002", toConsole, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newEndWorld(t)
			w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
			prepare(t, w)
			w.sweep(t, 10)
			w.rec.IDs = noIDs{} // any attempt to write would fail: an end without proof makes none
			moved, err := w.ends.EndEscalation(endCtx(t), workflows.EndRequest{TenantID: endTenant, CorrelationID: endCorrelation, InvestigationID: "inv_esc0001"})
			if err != nil || moved {
				t.Fatalf("moved %v, %v; want nothing moved and no error", moved, err)
			}
			w.mustBe(t, "inv_esc0001", "ESCALATING", 0)
			w.refused(t, "inv_esc0001")
		})
	}
}

// noIDs gives no Record event an id, so no event can be written.
type noIDs struct{}

func (noIDs) ID(string) (string, error) {
	return "", errors.New("synthetic: no event may be written here")
}

// refused makes the move to ESCALATED by hand, as the orchestrator's own login could, and wants the database to refuse it.
func (w *endWorld) refused(t *testing.T, inv string) {
	t.Helper()
	_, err := w.orch.Exec(endCtx(t), `UPDATE investigation SET state = 'ESCALATED', state_version = state_version + 1 WHERE tenant_id = $1 AND investigation_id = $2`, endTenant, inv)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23000" {
		t.Fatalf("a move to ESCALATED by hand: %v; want an integrity_constraint_violation", err)
	}
}

// A step of a handoff is not a handoff, nor is a later decision that is no ESCALATE, nor another tenant's handoff of the same correlation id: none hides the verified disposition, and the
// investigation still moves.
func TestA1869AnotherDecisionDoesNotHideTheVerifiedHandoff(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
	w.open(t, w.decide(t, endCorrelation, "arr0001", toConsole, nil))
	appendHandoffDecision(t, w.tr, w.rec, endTenant, endCorrelation, "step0001", 0, map[string]any{"disposition_decision_id": "dec_arr0001"})
	appendHandoffDecision(t, w.tr, w.rec, endTenant, endCorrelation, "allow001", 0, map[string]any{"decision_outcome": "ALLOW"})
	if _, err := w.admin.Exec(endCtx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_bb', 'B')`); err != nil {
		t.Fatal(err)
	}
	other := testpg.EmitterLogin(t, w.admin, w.dsn, "ten_bb", "core-trust")
	for i := range 4 { // later in its own chain than anything of this tenant's
		appendHandoffDecision(t, other, w.rec, "ten_bb", endCorrelation, fmt.Sprintf("other%03d", i), 0, nil)
	}
	w.sweep(t, 10)
	w.mustBe(t, "inv_esc0001", "ESCALATED", 1)
}

// A1882: even with a verified handoff, no state but ESCALATING reaches ESCALATED, in the table and in the database.
func TestA1882OnlyEscalatingReachesEscalated(t *testing.T) {
	w := newEndWorld(t)
	w.open(t, w.decide(t, endCorrelation, "arr0001", toConsole, nil))
	w.verify(t, 1)
	for i, from := range []string{"REJECTED_AT_GATE", "AWAITING_CLARIFICATION", "BLOCKED_UNKNOWN", "EXPLAINING", "EVALUATING", "EXPLAINING_BLOCKED"} {
		inv := fmt.Sprintf("inv_frm%04d", 2000+i)
		w.seed(t, inv, endCorrelation, from)
		w.refused(t, inv)
		if w.ends.machine.Table.Allowed(orchestrator.State(from), "ESCALATED") {
			t.Errorf("the table allows %s to ESCALATED", from)
		}
	}
}

// The sweep is what moves a handoff opened after its case ended: it verifies the opening and moves the investigation in one round. One page of what cannot move never starves the rest, and
// a tenant with no login is an error, never another tenant's sweep.
func TestA1891TheSweepMovesAnInvestigationOnceItsHandoffIsOpened(t *testing.T) {
	w := newEndWorld(t)
	for i := range 3 { // three that wait to be opened, ahead of the one that is
		corr := fmt.Sprintf("corr_wait%04d", i)
		w.seed(t, fmt.Sprintf("inv_aaa%04d", 1000+i), corr, "ESCALATING")
		w.decide(t, corr, fmt.Sprintf("wait%04d", i), toConsole, nil)
	}
	w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
	ref := w.decide(t, endCorrelation, "arr0001", toConsole, nil)
	w.sweep(t, 1)
	w.mustBe(t, "inv_esc0001", "ESCALATING", 0)
	w.open(t, ref)
	w.sweep(t, 1)
	w.mustBe(t, "inv_esc0001", "ESCALATED", 1)
	w.mustBe(t, "inv_aaa1000", "ESCALATING", 0)
	w.seed(t, "inv_esc0002", "corr_esc0002", "ESCALATING") // one that moved already takes no place on the page either
	w.open(t, w.decide(t, "corr_esc0002", "arr0002", toConsole, nil))
	w.sweep(t, 1)
	w.mustBe(t, "inv_esc0002", "ESCALATED", 1)
	if err := w.arrivals.SweepDue(endCtx(t), "ten_zz", 1); err == nil {
		t.Fatal("a tenant with no login was swept")
	}
	if _, err := chain.Verify(endCtx(t), w.admin, endTenant); err != nil {
		t.Fatalf("the Record does not verify: %v", err)
	}
}

// Two rounds at once move an investigation once.
func TestA1869ConcurrentSweepsMoveOnce(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
	w.open(t, w.decide(t, endCorrelation, "arr0001", toConsole, nil))
	c := endCtx(t)
	errs := make(chan error, 4)
	for range cap(errs) {
		go func() { errs <- w.arrivals.SweepDue(c, endTenant, 10) }()
	}
	for range cap(errs) {
		if err := <-errs; err != nil { // a round that came second is no failure: the workflow's end asks the same way and must not fail on it
			t.Errorf("a concurrent round: %v", err)
		}
	}
	w.mustBe(t, "inv_esc0001", "ESCALATED", 1)
}

func TestA1434AnEndOfAnotherCaseOrOfAnInvestigationNotEscalatingMovesNothing(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", "corr_esc0001", "ESCALATING")
	w.seed(t, "inv_esc0002", "corr_esc0002", "WAITING")
	if _, err := w.ends.EndEscalation(endCtx(t), workflows.EndRequest{TenantID: endTenant, CorrelationID: "corr_esc0002", InvestigationID: "inv_esc0001"}); !errors.Is(err, ErrEscalationEnd) {
		t.Fatalf("another correlation's investigation: %v; want ErrEscalationEnd", err)
	}
	if _, err := w.ends.EndEscalation(endCtx(t), workflows.EndRequest{TenantID: "ten_zz", CorrelationID: "corr_esc0001", InvestigationID: "inv_esc0001"}); !errors.Is(err, ErrEscalationEnd) {
		t.Fatalf("a tenant with no store: %v; want ErrEscalationEnd", err)
	}
	if moved, err := w.ends.EndEscalation(endCtx(t), workflows.EndRequest{TenantID: endTenant, CorrelationID: "corr_esc0002", InvestigationID: "inv_esc0002"}); err != nil || moved {
		t.Fatalf("an investigation that is WAITING: moved %v, %v; want nothing moved", moved, err)
	}
	for inv, st := range map[string]string{"inv_esc0001": "ESCALATING", "inv_esc0002": "WAITING"} {
		if s, _ := w.state(t, inv); s != st || len(w.changes(t, inv)) != 0 {
			t.Errorf("%s is %s with %d changes; want %s and none", inv, s, len(w.changes(t, inv)), st)
		}
	}
}

// A process that stops between any two of the four steps (the opening, its verdict, the row that says it was verified, the move) goes on from there after a restart, and nothing is written twice (REQ-TRU-010, INV-30).
func TestA1891AStopBetweenTheStepsOfAnArrivalDoublesNothing(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
	ref := w.decide(t, endCorrelation, "arr0001", toConsole, nil)
	count := func(where string) (opened, verdicts, moves int) {
		t.Helper()
		if err := w.admin.QueryRow(endCtx(t), `SELECT count(*) FILTER (WHERE event_type = 'HANDOFF_OPENED'), count(*) FILTER (WHERE event_type = 'VERDICT' AND payload ->> 'handoff_ref' = $1),
			count(*) FILTER (WHERE event_type = 'INVESTIGATION_STATE_CHANGED') FROM record_event`, ref).Scan(&opened, &verdicts, &moves); err != nil {
			t.Fatalf("%s: %v", where, err)
		}
		return opened, verdicts, moves
	}
	want := func(where string, o, v, m int) {
		t.Helper()
		if go1, gv, gm := count(where); go1 != o || gv != v || gm != m {
			t.Errorf("%s: %d openings, %d verdicts, %d moves; want %d, %d, %d", where, go1, gv, gm, o, v, m)
		}
	}
	w.sweep(t, 10)
	want("nobody opened it", 0, 0, 0)
	w.open(t, ref) // and the process stops
	want("opened, no verdict yet", 1, 0, 0)
	w.verify(t, 1) // and it stops before the move
	w.mustBe(t, "inv_esc0001", "ESCALATING", 0)
	want("verified, not moved", 1, 1, 0)
	for range 3 {
		w.open(t, ref)
		w.sweep(t, 10)
	}
	w.mustBe(t, "inv_esc0001", "ESCALATED", 1)
	want("after three more rounds", 1, 1, 1)
}
