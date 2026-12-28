package main

// EXE-18 (REQ-TRU-010, REQ-VER-004; INV-04, INV-21, INV-25, INV-30; A2037; SYNTHETIC): one handoff for each matter and reason. A decision is never dropped, so an evaluation that runs again over newer evidence puts a
// second ESCALATE on the Record; the console, the count, the opening and Outcome's verification still see one handoff. Trust's real intake and recorder run over one PostgreSQL.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/outcome/handoff"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

const ownEscalates = `SELECT count(*) FROM record_event WHERE event_type = 'DECISION_MADE' AND payload ->> 'decision_outcome' = 'ESCALATE'`

// escalate evaluates over the snapshot and wants an ESCALATE that Trust recorded.
func (w *us18World) escalate(snapshot string) {
	w.t.Helper()
	if res := w.evaluate(snapshot); res.Decision.Outcome() != decide.Escalate || res.DecisionID == "" {
		w.t.Fatalf("over %s: %s %v, %v; want a recorded ESCALATE", snapshot, res.Decision.Outcome(), reasonsOf(res.Decision), res.FailedError)
	}
}

func handoffs(t *testing.T, w *us18World, adm *pgxpool.Pool) []list.Row {
	t.Helper()
	p, err := list.Read(deadline(t), adm, w.clk, false, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	waits := 0
	for _, r := range p.Rows {
		if r.Waiting {
			waits++
		}
	}
	if n, err := list.Waiting(deadline(t), adm); err != nil || n != waits {
		t.Errorf("the count says %d, %v; the list shows %d waiting", n, err, waits)
	}
	return p.Rows
}

func TestA2037AMatterEvaluatedAgainIsStillOneHandoff(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		run       func(w *us18World, trust *handoffTrust)
		escalates int // on the Record: none is dropped
	}{
		"a crash after the decision, then newer evidence": {func(w *us18World, _ *handoffTrust) {
			w.escalate("evs_AA1")
			w.clk.Advance(time.Minute)
			w.escalate("evs_BB2")
		}, 2},
		"an activity replayed over the same evidence": {func(w *us18World, _ *handoffTrust) {
			w.escalate("evs_AA1")
			w.clk.Advance(time.Minute)
			w.escalate("evs_AA1")
		}, 1},
		"a WAIT evaluated again, twice": {func(w *us18World, trust *handoffTrust) {
			trust.wait = true
			if o := w.evaluate("evs_AA1").Decision.Outcome(); o != decide.Wait {
				w.t.Fatalf("while the evidence converges: %s, want WAIT", o)
			}
			trust.wait = false
			w.escalate("evs_BB2")
			w.escalate("evs_CC3")
		}, 2},
		"two evaluations at once": {func(w *us18World, _ *handoffTrust) {
			var wg sync.WaitGroup
			for _, s := range []string{"evs_AA1", "evs_BB2"} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					if _, err := w.svc.Evaluate(ctx, w.request(s)); err != nil {
						w.t.Error(err)
					}
				}()
			}
			wg.Wait()
		}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			w, trust, adm := newHandoffWorld(t)
			for _, s := range []string{"AA1", "BB2", "CC3"} {
				w.seal(s, us18Pack.Before)
			}
			c.run(w, trust)
			if n := w.count(ownEscalates); n != c.escalates {
				t.Errorf("%d ESCALATE decisions on the Record, want %d", n, c.escalates)
			}
			if rows := handoffs(t, w, adm); len(rows) != 1 || !rows[0].Waiting {
				t.Errorf("%d handoffs in the console: %+v; want one, waiting", len(rows), rows)
			}
		})
	}
}

// Another reason is another handoff, and an operator who opened one still sees the other wait.
func TestA2037AnotherReasonIsAnotherHandoff(t *testing.T) {
	t.Parallel()
	w, trust, adm := newHandoffWorld(t)
	w.seal("AA1", us18Pack.Before)
	w.seal("BB2", us18Pack.Before)
	w.escalate("evs_AA1")
	trust.reason = "zz.reason.another"
	w.escalate("evs_BB2")
	rows := handoffs(t, w, adm)
	if len(rows) != 2 || rows[0].Reason == rows[1].Reason {
		t.Fatalf("%+v; want two handoffs, one for each reason", rows)
	}
	w.openRef(adm, rows[0].Ref)
	if rows = handoffs(t, w, adm); rows[0].Waiting || !rows[1].Waiting {
		t.Errorf("%+v; want the opened one done and the other waiting", rows)
	}
}

// openRef opens a handoff by a reference and returns what the store says of it.
func (w *us18World) openRef(adm *pgxpool.Pool, ref string) (o openstore.Opening, first bool) {
	w.t.Helper()
	inTx(w.t, adm, func(tx pgx.Tx) (err error) {
		o, first, err = (&openstore.Store{Appender: w.app()}).Open(deadline(w.t), tx, confTenant, endOperator, ref)
		return err
	})
	return o, first
}

// The whole path: the process stops after the decision and before the investigation moves, the run starts again over newer evidence, and an operator opens the handoff by either decision's reference. It is opened once,
// verified once, and the investigation ends ESCALATED.
func TestA2037AMatterDecidedTwiceIsOpenedAndVerifiedOnce(t *testing.T) {
	t.Parallel()
	for name, byLater := range map[string]bool{"by the first decision's reference": false, "by the later one's": true} {
		t.Run(name, func(t *testing.T) {
			w, _, adm := newHandoffWorld(t)
			w.seal("AA1", us18Pack.Before)
			w.escalate("evs_AA1")
			w.clk.Advance(time.Minute)
			w.seal("BB2", us18Pack.Before)
			if res, err := w.run.RunWrite(deadline(t), us18Session, us18Turn); err != nil || res.Investigation.State != "ESCALATING" {
				t.Fatalf("the run again: %+v, %v", res, err)
			}
			refs := make([]string, 0, 2)
			rows, err := w.admin.Query(deadline(t), `SELECT 'hof_' || substr(object_ref, 5) FROM record_event WHERE event_type = 'DECISION_MADE' ORDER BY seq`)
			if err != nil {
				t.Fatal(err)
			}
			if refs, err = pgx.AppendRows(refs, rows, pgx.RowTo[string]); err != nil || len(refs) != 2 {
				t.Fatalf("%v, %v; want two decisions", refs, err)
			}
			ref, other := refs[0], refs[1]
			if byLater {
				ref, other = other, ref
			}
			o, first := w.openRef(adm, ref)
			if !first || o.HandoffRef != refs[0] {
				t.Errorf("opened %+v, first %v; want the one handoff, %s", o, first, refs[0])
			}
			if again, first := w.openRef(adm, other); first || again != o {
				t.Errorf("the other reference: %+v, first %v; want the same opening", again, first)
			}
			if rows := handoffs(t, w, adm); len(rows) != 1 || rows[0].Waiting || rows[0].Status != list.DeliveredOpened {
				t.Errorf("after the opening: %+v", rows)
			}
			arrive := w.arrivals()
			arrive(1)
			arrive(0)
			if s := w.stateOf(); s != "ESCALATED" {
				t.Errorf("the investigation is %s, want ESCALATED", s)
			}
			if n := w.count(`SELECT count(*) FROM record_event WHERE event_type = 'HANDOFF_OPENED'`); n != 1 {
				t.Errorf("%d HANDOFF_OPENED, want 1", n)
			}
			if _, err := chain.Verify(deadline(t), w.admin, confTenant); err != nil {
				t.Errorf("the Record does not verify: %v", err)
			}
		})
	}
}

// arrivals gives one round of Outcome's verifier and of the move it allows; the round wants that many openings verified.
func (w *us18World) arrivals() func(opened int) {
	w.t.Helper()
	v := &handoff.Verifier{Pool: testpg.TenantLogin(w.t, w.admin, w.admin.Config().ConnString(), "outcome_rw", confTenant), Rec: w.app(), RollbackTimeout: 5 * time.Second}
	ends, err := newEscalationEnds(w.rec)
	if err != nil {
		w.t.Fatal(err)
	}
	a := handoffArrivals{Verifiers: map[string]*handoff.Verifier{confTenant: v}, Ends: ends}
	return func(opened int) {
		w.t.Helper()
		if rep, err := v.SweepDue(deadline(w.t), confTenant, 10); err != nil || rep.Opened != opened {
			w.t.Errorf("the verifier: %+v, %v; want %d opened", rep, err, opened)
		}
		if err := a.SweepDue(deadline(w.t), confTenant, 10); err != nil {
			w.t.Errorf("the round: %v", err)
		}
	}
}

func (w *us18World) stateOf() (s string) {
	w.t.Helper()
	if err := w.admin.QueryRow(deadline(w.t), `SELECT state FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, confTenant, us18Inv).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}
