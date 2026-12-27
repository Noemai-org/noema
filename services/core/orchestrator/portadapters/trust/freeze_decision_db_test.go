package trustport

// RES-02, RES-04 (REQ-RES-002, INV-11, INV-16, INV-20; PERD 32.4, EC-E16; A793, A794, A831): the freeze row in the transaction of the decision, through the real adapter, Writer and Record on a real
// PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// newFrzDecisionWorld is the freeze world whose Recorder writes the freeze rows of its decisions.
func newFrzDecisionWorld(t *testing.T) *frzWorld {
	t.Helper()
	w := newFrzWorld(t)
	w.writer().Freezes = w.row
	return w
}

func (w *frzWorld) writer() *recorder.Writer { return w.a.writer.(*recorder.Writer) }

// frzDecision is an ESCALATE of a turn whose reconciliation froze recTarget for the cause.
func frzDecision(t *testing.T, n int, cause reconcile.FreezeCause) intake.RecordRequest {
	t.Helper()
	r := recEarlyEscalate(t, fmt.Sprintf("0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4c%02d", n))
	class := reconcile.ContradictoryState
	if cause == reconcile.CauseCompensation {
		class = reconcile.CompensationConfirmed
	}
	r.Reconciliation = &intake.RecordReconciliation{Classification: string(class), FactStatus: "KNOWN"}
	r.Freeze = &reconcile.FreezeSet{TenantID: recTenant, CorrelationID: r.CorrelationID, Target: recTarget, RulesetID: "syn.recon.rules@2", RuleID: "R4@2", Evidence: []string{"ev_A1"}, Cause: cause}
	return r
}

func (w *frzWorld) types(t *testing.T) string {
	t.Helper()
	rows, err := chain.ReadChain(recCtx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		out = append(out, r.EventType)
	}
	return strings.Join(out, ",")
}

const frzSetChain = "STATE_RECONCILED,CONTRADICTION_FREEZE_SET,DECISION_MADE"

// REQ-RES-002, A794: the row, its event and the decision are one commit, for either cause; from then on no step on the target gets a permission, so no grant can be issued for it (INV-20).
func TestADecisionThatFreezesItsTargetWritesTheRowAndNoStepOnTheTargetIsPermittedAfterIt(t *testing.T) {
	for _, cause := range []reconcile.FreezeCause{reconcile.CauseContradiction, reconcile.CauseCompensation} {
		w, steps, snap := frzStepWorld(t)
		w.writer().Freezes = w.row
		if _, err := steps.StepFacts(recCtx(t), snap, svfStep()); err != nil {
			t.Fatalf("%s: before the decision: %v", cause, err)
		}
		got, err := w.a.Record(recCtx(t), frzDecision(t, 10, cause))
		if err != nil || got.DecisionID == "" || len(got.GrantIDs) != 0 {
			t.Fatalf("%s: %+v %v", cause, got, err)
		}
		if ev := w.types(t); ev != frzSetChain {
			t.Fatalf("%s: events %s, want %s", cause, ev, frzSetChain)
		}
		if s := reconcile.ReadFreeze(recCtx(t), w.row, recTenant, recTarget); !frozenOnRecord(s) {
			t.Errorf("%s: the target reads %v, want a recorded freeze", cause, s)
		}
		if _, err := steps.StepFacts(recCtx(t), snap, svfStep()); !errors.Is(err, ErrStepPermission) {
			t.Errorf("%s: a step on the frozen target: %v, want ErrStepPermission", cause, err)
		}
	}
}

// EC-E16: the database refuses DECISION_MADE after the freeze row was appended: nothing of the decision remains, the freeze row neither.
func TestTheFreezeRowIsRolledBackWithItsDecision(t *testing.T) {
	w := newFrzDecisionWorld(t)
	if _, err := w.admin.Exec(recCtx(t), `CREATE FUNCTION synthetic_refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.event_type = 'DECISION_MADE' THEN RAISE EXCEPTION 'synthetic refusal'; END IF; RETURN NEW; END $$;
		CREATE TRIGGER synthetic_refuse BEFORE INSERT ON record_event FOR EACH ROW EXECUTE FUNCTION synthetic_refuse()`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.a.Record(recCtx(t), frzDecision(t, 11, reconcile.CauseContradiction)); err == nil {
		t.Fatal("the decision was recorded without its event")
	}
	if rec, _, ev := w.rows(t); rec != 0 || ev != 0 {
		t.Fatalf("%d records and %d events remain (%s)", rec, ev, w.types(t))
	}
	if _, err := w.admin.Exec(recCtx(t), `DROP TRIGGER synthetic_refuse ON record_event`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.a.Record(recCtx(t), frzDecision(t, 11, reconcile.CauseContradiction)); err != nil || w.types(t) != frzSetChain {
		t.Fatalf("the retry of the decision: %v, events %s", err, w.types(t))
	}
}

// A794, A831: a replay and a second decision find the open row and write none; a freeze of the other cause is its own row, because clearing a contradiction never lifts a compensation; and a row that
// was cleared is written again by the next decision that finds the contradiction.
func TestOneRowOfEachCauseIsOpenAtATime(t *testing.T) {
	w := newFrzDecisionWorld(t)
	var last intake.RecordResult
	record := func(n int, cause reconcile.FreezeCause) {
		t.Helper()
		var err error
		if last, err = w.a.Record(recCtx(t), frzDecision(t, n, cause)); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range []struct {
		n     int
		cause reconcile.FreezeCause
		want  int
	}{{20, reconcile.CauseContradiction, 1}, {20, reconcile.CauseContradiction, 1}, {21, reconcile.CauseContradiction, 1}, {22, reconcile.CauseCompensation, 2}, {23, reconcile.CauseCompensation, 2},
		{24, reconcile.CauseContradiction, 2}} {
		if record(c.n, c.cause); len(w.events(t)) != c.want {
			t.Fatalf("decision %d (%s): %d freeze rows, want %d", i, c.cause, len(w.events(t)), c.want)
		}
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: recTarget, By: reconcile.ClearedByEscalation, DecisionID: last.DecisionID}); err != nil {
		t.Fatal(err)
	}
	if record(25, reconcile.CauseContradiction); len(w.events(t)) != 4 {
		t.Errorf("%d freeze events after a clearing and a new contradiction, want 4 (two SET, one CLEARED, one new SET)", len(w.events(t)))
	}
}

// Decisions about one target at the same time write one row between them, and every one of them is recorded.
func TestDecisionsAtOnceAboutOneTargetWriteOneFreezeRow(t *testing.T) {
	w := newFrzDecisionWorld(t)
	const n = 8
	var reqs []intake.RecordRequest
	for i := range n {
		reqs = append(reqs, frzDecision(t, 30+i, reconcile.CauseContradiction))
	}
	errs := make(chan error, n)
	for _, r := range reqs {
		go func() { _, err := w.a.Record(recCtx(t), r); errs <- err }()
	}
	for range n {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if rec, _, _ := w.rows(t); rec != n || len(w.events(t)) != 1 {
		t.Errorf("%d decisions and %d freeze rows, want %d and 1", rec, len(w.events(t)), n)
	}
}

// INV-11, INV-16: a freeze that is not this decision's, does not follow from its reconciliation, or cannot be answered for is refused before anything is written.
func TestAFreezeThatIsNotThisDecisionsOrCannotBeAnsweredIsRefused(t *testing.T) {
	w := newFrzDecisionWorld(t)
	noReader := NewFreezeRow(FreezeRowConfig{Begin: w.row.c.Begin, Reads: func(string) chain.Queryer { return nil }, Appender: w.row.c.Appender})
	wrongLogin := NewFreezeRow(FreezeRowConfig{Begin: w.row.c.Begin, Reads: func(string) chain.Queryer { return w.trust }, Appender: w.row.c.Appender})
	for name, c := range map[string]struct {
		spoil func(r *intake.RecordRequest)
		rows  recorder.FreezeRows
		want  error
	}{
		"another tenant":               {func(r *intake.RecordRequest) { r.Freeze.TenantID = "ten_bb" }, w.row, recorder.ErrRequest},
		"another correlation":          {func(r *intake.RecordRequest) { r.Freeze.CorrelationID = "corr_ZZZ999" }, w.row, recorder.ErrRequest},
		"no target":                    {func(r *intake.RecordRequest) { r.Freeze.Target = "" }, w.row, recorder.ErrRequest},
		"no rule set":                  {func(r *intake.RecordRequest) { r.Freeze.RulesetID = "" }, w.row, recorder.ErrRequest},
		"no reconciliation":            {func(r *intake.RecordRequest) { r.Reconciliation = nil }, w.row, recorder.ErrRequest},
		"a classification that agrees": {func(r *intake.RecordRequest) { r.Reconciliation.Classification = "SUCCESS_CONFIRMED" }, w.row, recorder.ErrRequest},
		"the cause of the other kind":  {func(r *intake.RecordRequest) { r.Freeze.Cause = reconcile.CauseCompensation }, w.row, recorder.ErrRequest},
		"no freeze rows wired":         {nil, nil, recorder.ErrFreezeNotWired},
		"freeze rows not configured":   {nil, &FreezeRow{}, ErrFreezeConfig},
		"no reader for the tenant":     {nil, noReader, nil},
		"a login that may not read":    {nil, wrongLogin, nil},
	} {
		r := frzDecision(t, 40, reconcile.CauseContradiction)
		if c.spoil != nil {
			c.spoil(&r)
		}
		w.writer().Freezes = c.rows
		if _, err := w.a.Record(recCtx(t), r); err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: err %v, want a refusal (%v)", name, err, c.want)
		}
		if ev := w.types(t); ev != "" {
			t.Fatalf("%s: events %s, want none", name, ev)
		}
	}
}

// The freeze row of a huge evidence list is written whole and read back; the lock and the read end with the caller's context.
func TestAFreezeRowWithManyEvidenceItemsIsWrittenWholeAndACancelledCallWritesNone(t *testing.T) {
	w := newFrzDecisionWorld(t)
	r := frzDecision(t, 50, reconcile.CauseContradiction)
	r.Freeze.Evidence = slices.Repeat([]string{"ev_synth/entity"}, 2000)
	dead, cancel := context.WithCancel(recCtx(t))
	cancel()
	if _, err := w.a.Record(dead, r); err == nil || w.types(t) != "" {
		t.Fatalf("a cancelled call: %v, events %s", err, w.types(t))
	}
	if _, err := w.a.Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	rows := w.events(t)
	if len(rows) != 1 {
		t.Fatalf("%d freeze rows, want one", len(rows))
	}
	var got struct {
		Evidence []map[string]string `json:"evidence"`
	}
	if err := json.Unmarshal([]byte(*rows[0].Payload), &got); err != nil || len(got.Evidence) != 2000 {
		t.Fatalf("%d evidence items, %v; want 2000", len(got.Evidence), err)
	}
	for _, e := range got.Evidence {
		if len(e) != 2 || e["evidence_id"] != "ev_synth" || e["entity"] != "entity" {
			t.Fatalf("evidence item %v", e)
		}
	}
}
