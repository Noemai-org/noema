package trustport

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// A1116 item 1, A1086, REQ-EXE-009 (EXE-14; SYNTHETIC data): a step the composition's facts name a slot family for reaches the Writer as a governed step. Its subject is the step's own
// target, which the sealed facts resolved against the evidence (never a member the request could carry), its epoch is the facts', and a step the facts give no slot is not governed.
func TestAGovernedStepReachesTheWriterWithItsFamilyItsTargetAsSubjectAndItsEpoch(t *testing.T) {
	r := recRequest(t, 2)
	f := newRecFacts()
	for range r.Steps {
		f.f.Steps = append(f.f.Steps, RecordStepFacts{TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: recTarget, Source: "fin.src.ledger", VersionToken: "v7"}}})
	}
	f.f.Steps[0].Slot = &SlotFacts{Family: "fin.slot.original", Epoch: 1}
	w := &recWriter{res: recGrants(2)}
	if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, f, w).Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	q := w.got[0]
	if s := q.Steps[0].Slot; s == nil || s.Family != "fin.slot.original" || s.SubjectRef != recTarget || s.Epoch != 1 {
		t.Fatalf("step 0 slot %+v; want family fin.slot.original, subject %s, epoch 1", s, recTarget)
	}
	if q.Steps[1].Slot != nil {
		t.Fatalf("step 1 slot %+v; the facts gave it none", q.Steps[1].Slot)
	}
}

// A grant the Writer returns as a decision-grant.v2 counts as the step's grant, and its id is returned like any other (the intake's shape check, A456).
func TestAV2GrantIsTheStepsGrantAndItsIdIsReturned(t *testing.T) {
	r := recRequest(t, 1)
	f := newRecFacts()
	w := &recWriter{res: recorder.Result{Record: contracts.DecisionRecordV2{DecisionId: "dec_01DEC"}, GrantsV2: []contracts.DecisionGrantV2{{GrantId: "grt_0AXX"}}}}
	got, err := recAdapter(t, &recBegin{tx: &recTx{}}, f, w).Record(recCtx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GrantIDs) != 1 || got.GrantIDs[0] != "grt_0AXX" {
		t.Fatalf("grant ids %v", got.GrantIDs)
	}
}
