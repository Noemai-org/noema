package trustport

// RES-02 (A1966; REQ-RES-002, INV-11, INV-20; A802): a target an operator cleared freezes again only when the evidence differs from what the operator cleared. Real adapter, Writer and Record on a
// real PostgreSQL; the operator's clearing is written as the control plane writes it, by the `admin` emitter. All data is SYNTHETIC.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

var (
	factsSeen  = "sha256:" + strings.Repeat("a", 64)
	factsOther = "sha256:" + strings.Repeat("b", 64)
)

// freezeOn records a decision that finds the cause on the evidence of the content hash, and returns the freeze rows of the chain after it.
func (w *frzWorld) freezeOn(t *testing.T, n int, cause reconcile.FreezeCause, content string) []chain.Row {
	t.Helper()
	r := frzDecision(t, n, cause)
	r.Freeze.EvidenceContentHash = content
	if _, err := w.a.Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	return w.events(t)
}

// operatorClears writes the clearing of the row as the control plane does (cmd/ops): the admin emitter, the certificate's name and the row it lifts.
func (w *frzWorld) operatorClears(t *testing.T, login *pgxpool.Pool, row chain.Row) {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, w.admin, "recorder", nil, "admin")}
	tx, err := login.Begin(recCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Append(recCtx(t), tx, chain.Event{TenantID: recTenant, CorrelationID: row.CorrelationID, WrittenBy: adminEmitter, Actor: adminEmitter + ":ops-synthetic", EventType: eventCleared, ObjectRef: row.EventID,
		Payload: map[string]any{"freeze_event_id": row.EventID, "decision_id": "dec_SYNTH0001", "cleared_by": "OPERATOR"}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(recCtx(t)); err != nil {
		t.Fatal(err)
	}
}

func (w *frzWorld) operator(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testpg.EmitterLogin(t, w.admin, w.admin.Config().ConnString(), recTenant, "admin")
}

func (w *frzWorld) target(t *testing.T) reconcile.RecordedFreeze {
	t.Helper()
	return reconcile.ReadFreeze(recCtx(t), w.row, recTenant, recTarget)
}

// frozenOnRecord: the Record was read and holds a freeze that is not cleared, whichever cause it was set for.
func frozenOnRecord(s reconcile.RecordedFreeze) bool {
	return s != reconcile.FreezeUnknown && reconcile.EffectiveFrozen(false, s)
}

func TestATargetAnOperatorClearedFreezesAgainOnlyWhenTheEvidenceDiffers(t *testing.T) {
	const cause = reconcile.CauseCompensation
	w := newFrzDecisionWorld(t)
	op := w.operator(t)
	rows := w.freezeOn(t, 60, cause, factsSeen)
	if len(rows) != 1 || !strings.Contains(*rows[0].Payload, factsSeen) {
		t.Fatalf("%d freeze rows, want one that names the evidence it was found on", len(rows))
	}
	w.operatorClears(t, op, rows[0])
	if rows = w.freezeOn(t, 61, cause, factsSeen); len(rows) != 2 || w.target(t) != reconcile.FreezeCleared {
		t.Fatalf("the evidence the operator cleared: %d freeze events, state %v; want the SET and its clearing, and a cleared target", len(rows), w.target(t))
	}
	if rows = w.freezeOn(t, 62, cause, factsOther); len(rows) != 3 || !frozenOnRecord(w.target(t)) {
		t.Fatalf("other evidence: %d freeze events, state %v; want a new SET", len(rows), w.target(t))
	}
	w.operatorClears(t, op, rows[2])
	if rows = w.freezeOn(t, 63, cause, factsSeen); len(rows) != 5 || w.target(t) != reconcile.FreezeRecorded { // the first evidence again: the last clearing was of the other
		t.Fatalf("the evidence of an older clearing: %d freeze events, state %v; want a new SET", len(rows), w.target(t))
	}
}

// INV-20: what is not known to be the evidence an operator cleared freezes. An evidence hash that is missing now or on the cleared row, and a contradiction that Trust itself cleared, each freeze again.
func TestEvidenceThatIsNotKnownToBeWhatTheOperatorClearedFreezesAgain(t *testing.T) {
	for name, c := range map[string]struct{ before, after string }{"none now": {factsSeen, ""}, "none on the cleared row": {"", factsSeen}, "none at all": {"", ""}} {
		w := newFrzDecisionWorld(t)
		w.operatorClears(t, w.operator(t), w.freezeOn(t, 64, reconcile.CauseCompensation, c.before)[0])
		if rows := w.freezeOn(t, 65, reconcile.CauseCompensation, c.after); len(rows) != 3 {
			t.Errorf("%s: %d freeze events, want a new SET", name, len(rows))
		}
	}
	w := newFrzDecisionWorld(t)
	w.freezeOn(t, 66, reconcile.CauseContradiction, factsSeen)
	last, err := w.a.Record(recCtx(t), frzDecision(t, 67, reconcile.CauseContradiction))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: recTarget, By: reconcile.ClearedByEscalation, DecisionID: last.DecisionID}); err != nil {
		t.Fatal(err)
	}
	if rows := w.freezeOn(t, 68, reconcile.CauseContradiction, factsSeen); len(rows) != 3 {
		t.Errorf("a contradiction Trust cleared: %d freeze events, want a new SET", len(rows))
	}
}

// chainReads counts the reads of the whole chain.
type chainReads struct {
	chain.Queryer
	whole int
}

func (c *chainReads) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "record_read_chain_t") {
		c.whole++
	}
	return c.Queryer.Query(ctx, sql, args...)
}

// DEBT-60: neither a decision that freezes its target nor the question whether a target is frozen reads the tenant's whole chain.
func TestTheFreezeOfATargetIsReadWithoutTheWholeChain(t *testing.T) {
	w := newFrzDecisionWorld(t)
	reads := &chainReads{Queryer: w.reader}
	w.row.c.Reads = func(string) chain.Queryer { return reads }
	w.freezeOn(t, 69, reconcile.CauseCompensation, factsSeen)
	if s := w.target(t); !frozenOnRecord(s) || reads.whole != 0 {
		t.Errorf("state %v after %d reads of the whole chain, want a recorded freeze and none", s, reads.whole)
	}
}
