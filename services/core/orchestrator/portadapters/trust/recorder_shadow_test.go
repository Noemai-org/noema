package trustport

// TRU-RELEASE-2b (A2026; REQ-TRU-001, REQ-TRU-017; INV-03): the adapter carries the intake's answer about a write to the Writer, and the Writer's answer that the capability is in SHADOW back to the intake: a
// decision with its write steps and no grant. A missing grant with no word of SHADOW stays refused and rolled back. SYNTHETIC data.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// A2026: what T3 learned goes to the Writer as it is, true, false or nothing.
func TestTheWriterIsToldWhatTheIntakeLearnedAboutAWrite(t *testing.T) {
	yes, no := true, false
	for name, want := range map[string]*bool{"a write": &yes, "a read": &no, "never asked": nil} {
		r := recRequest(t, 1)
		r.WriteNeeded = want
		w := &recWriter{res: recGrants(1)}
		if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := w.got[0].WriteNeeded
		if (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Errorf("%s: the Writer was told %v, want %v", name, got, want)
		}
	}
}

// A2026: a SHADOW decision comes back with its steps and none of their grants, says so, and is committed (the Record holds the decision it would have made).
func TestAShadowAnswerHasNoGrantAndIsCommitted(t *testing.T) {
	w := &recWriter{res: recorder.Result{Record: contracts.DecisionRecordV2{DecisionId: "dec_01DEC"}, Shadow: true}}
	tx := &recTx{}
	got, err := recAdapter(t, &recBegin{tx: tx}, newRecFacts(), w).Record(recCtx(t), recRequest(t, 2))
	if err != nil || !got.Shadow || len(got.GrantIDs) != 0 || got.DecisionID != "dec_01DEC" {
		t.Fatalf("%+v %v", got, err)
	}
	if tx.commits != 1 || tx.rollbacks != 0 {
		t.Errorf("commits %d rollbacks %d", tx.commits, tx.rollbacks)
	}
}

// A2026: SHADOW with a grant is not an answer a write gives; a missing grant without SHADOW still is not either.
func TestAShadowAnswerWithAGrantAndAMissingGrantWithoutShadowAreRefusedAndRolledBack(t *testing.T) {
	for name, res := range map[string]recorder.Result{
		"shadow and a grant":       {Record: contracts.DecisionRecordV2{DecisionId: "dec_01DEC"}, Grants: recGrants(1).Grants, Shadow: true},
		"no grant and no shadow":   {Record: contracts.DecisionRecordV2{DecisionId: "dec_01DEC"}},
		"one grant of two, shadow": {Record: contracts.DecisionRecordV2{DecisionId: "dec_01DEC"}, Grants: recGrants(1).Grants, Shadow: true},
	} {
		tx := &recTx{}
		_, err := recAdapter(t, &recBegin{tx: tx}, newRecFacts(), &recWriter{res: res}).Record(recCtx(t), recRequest(t, 2))
		if err == nil || tx.commits != 0 || tx.rollbacks != 1 {
			t.Errorf("%s: err %v commits %d rollbacks %d", name, err, tx.commits, tx.rollbacks)
		}
	}
}
