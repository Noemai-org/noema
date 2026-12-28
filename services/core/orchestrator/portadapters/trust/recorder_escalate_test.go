package trustport

// REQ-TRU-010, REQ-TRU-012; INV-21, INV-25 (TRU-10; A2309): an ESCALATE is a Trust decision of its own, with no step and no grant, recorded once for one input. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// escalateRecord is a record request of an ESCALATE decision with no step and no plan hash; n is its intent hash (recHash(n)), so n = 1 is the intent of recRequest. Its sealed snapshot is
// its own, so it is another input than recRequest.
func escalateRecord(t *testing.T, n byte) intake.RecordRequest {
	t.Helper()
	r := rnaRequest(t, "REJECT", false)
	b := recBuilderAt(t, "evs_01DSP")
	reason, err := decide.Core("NOT_AUTHORIZED")
	if err != nil {
		t.Fatal(err)
	}
	u, ok := decide.Admit(decide.IntentView{Version: 2, MaterialFlags: []string{"X"}}).Unresolved()
	if !ok {
		t.Fatal("not unresolved")
	}
	d, err := u.Escalate(reason)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	digest, err := b.Digest()
	if err != nil {
		t.Fatal(err)
	}
	r.Decision, r.Evaluated, r.BasisDigest, r.IntentHash = d, b.Sealed(), digest, recHash(n)
	return r
}

// The second Record of the same ESCALATE returns the first's decision ID and writes nothing (A186); another input is another decision; and a later write of the same intent stands on its own.
func TestAnEscalateIsRecordedOnceAndALaterWriteStandsOnItsOwn(t *testing.T) {
	w := newRecWorld(t)
	first, err := w.a.Record(recCtx(t), escalateRecord(t, 1))
	if err != nil || first.DecisionID == "" || len(first.GrantIDs) != 0 {
		t.Fatalf("the first record: %+v, %v; want a decision ID and no grant", first, err)
	}
	r0, g0, e0 := w.rows(t)
	second, err := w.a.Record(recCtx(t), escalateRecord(t, 1))
	if err != nil || second.DecisionID != first.DecisionID || len(second.GrantIDs) != 0 {
		t.Fatalf("the replay: %+v, %v; want the stored decision %q", second, err, first.DecisionID)
	}
	if r1, g1, e1 := w.rows(t); r1 != r0 || g1 != g0 || e1 != e0 {
		t.Errorf("a replay changed the rows: records %d to %d, grants %d to %d, events %d to %d", r0, r1, g0, g1, e0, e1)
	}
	other, err := w.a.Record(recCtx(t), escalateRecord(t, 41))
	if err != nil || other.DecisionID == first.DecisionID {
		t.Errorf("another input returned %+v, %v; want a new decision", other, err)
	}
	act, err := w.a.Record(recCtx(t), recRequest(t, 1))
	if err != nil || len(act.GrantIDs) != 1 {
		t.Fatalf("a write of the same intent: %+v, %v; want one grant", act, err)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record WHERE disposition_decision_id IS NOT NULL`); n != 0 {
		t.Errorf("%d decisions name a handoff", n)
	}
	if n, err := chain.Verify(recCtx(t), w.admin, recTenant); err != nil || n == 0 {
		t.Fatalf("chain verify: %d %v", n, err)
	}
}
