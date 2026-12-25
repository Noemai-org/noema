package trustport

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// A1116 item 1, A1086, REQ-EXE-009 (EXE-14; SYNTHETIC data): a step the composition's facts name a slot family for reaches the Writer as a governed step. Its subject is the step's own
// target, which the sealed facts resolved against the evidence (never a member the request could carry), its epoch is the facts', and a step the facts give no slot is not governed.
func TestAGovernedStepReachesTheWriterWithItsFamilyItsTargetAsSubjectAndItsEpoch(t *testing.T) {
	r := recRequest(t, 2)
	f := newRecFacts()
	for range r.Steps {
		f.f.Steps = append(f.f.Steps, RecordStepFacts{TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: recTarget, Source: "zed.src.book", VersionToken: "v7"}}})
	}
	f.f.Steps[0].Slot = &SlotFacts{Family: "zed.slot.original", Epoch: 1}
	w := &recWriter{res: recGrants(2)}
	if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, f, w).Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	q := w.got[0]
	if s := q.Steps[0].Slot; s == nil || s.Family != "zed.slot.original" || s.SubjectRef != recTarget || s.Epoch != 1 {
		t.Fatalf("step 0 slot %+v; want family zed.slot.original, subject %s, epoch 1", s, recTarget)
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

// BEN-39 P5b (A1490 D5 and D13, S4; SYNTHETIC data): the delegation of an agent's ALLOW reaches the Writer on every step, so every grant of the decision is issued as an agent's; a
// person's ALLOW gives none, and a delegation that is not the contract's form is refused before anything is written.
func TestAnAgentsDelegationReachesTheWriterOnEveryStep(t *testing.T) {
	r := recRequest(t, 2)
	r.Agent = &intake.AgentActor{DelegationRef: "dlg_synth01"}
	w := &recWriter{res: recGrants(2)}
	if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	for i, s := range w.got[0].Steps {
		if s.Agent == nil || s.Agent.DelegationRef != "dlg_synth01" {
			t.Fatalf("step %d agent %+v; want dlg_synth01", i, s.Agent)
		}
	}
	r = recRequest(t, 1)
	w = &recWriter{res: recGrants(1)}
	if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	if s := w.got[0].Steps[0]; s.Agent != nil {
		t.Fatalf("a person's step carries agent %+v", s.Agent)
	}
	for _, ref := range []string{"", "dlg_a", "usr_synth01", "dlg_synth 01"} {
		r = recRequest(t, 1)
		r.Agent = &intake.AgentActor{DelegationRef: ref}
		w = &recWriter{res: recGrants(1)}
		if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); !errors.Is(err, ErrRecordRequest) || len(w.got) != 0 {
			t.Errorf("delegation %q: %v, %d writes; want ErrRecordRequest and none", ref, err, len(w.got))
		}
	}
}
